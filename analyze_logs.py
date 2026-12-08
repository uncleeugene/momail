#!/usr/bin/env python3
import sys
import re
import argparse
from datetime import datetime, timedelta
from collections import defaultdict
import json
import os
import urllib.request

# momail's session history (session_history, sessions.jsonl by default) has
# one JSON object per session. Older momail wrote a text session log
# (session_log) instead, and the main log has the same lines; both are still
# read, line by line, with this pattern:
# Example: 2026/02/20 19:37:47 SESSION IN 2:5083/85.1 OK R:0/0 S:0/0 Time:1ms
LOG_PATTERN = re.compile(
    r'^(?P<date>\d{4}/\d{2}/\d{2}) (?P<time>\d{2}:\d{2}:\d{2}) SESSION (?P<direction>\w+) (?P<address>\S+) (?P<status>\w+) R:(?P<r_files>\d+)/(?P<r_bytes>\d+) S:(?P<s_files>\d+)/(?P<s_bytes>\d+) Time:(?P<duration>\S+)$'
)

def parse_duration(duration_str):
    """Parses Go-style duration strings (e.g., 1ms, 2m0.007s, 0s) into seconds."""
    total_seconds = 0.0
    s = duration_str
    
    # Parse Hours
    if 'h' in s:
        parts = s.split('h', 1)
        total_seconds += float(parts[0]) * 3600
        s = parts[1]
    
    # Parse Minutes (ensure we don't confuse 'm' with 'ms')
    if 'm' in s and not s.endswith('ms') and not 'ms' in s.split('m')[0]: 
        parts = s.split('m', 1)
        total_seconds += float(parts[0]) * 60
        s = parts[1]
        
    # Parse Seconds (ensure we don't confuse 's' with 'ms', 'us', 'ns')
    if 's' in s and not s.endswith('ms') and not s.endswith('us') and not s.endswith('ns'):
        parts = s.split('s', 1)
        total_seconds += float(parts[0])
        s = parts[1]
        
    # Parse Milliseconds
    if 'ms' in s:
        parts = s.split('ms', 1)
        total_seconds += float(parts[0]) / 1000
        s = parts[1]
        
    return total_seconds

FRACTION = re.compile(r'\.(\d+)')

def parse_time(value):
    """Parses Go's RFC 3339 time (nanoseconds, Z or an offset) into local time."""
    if not value or value.startswith('0001-'):
        return None
    value = value.replace('Z', '+00:00')
    value = FRACTION.sub(lambda m: '.' + m.group(1)[:6].ljust(6, '0'), value, count=1)
    return datetime.fromisoformat(value).astimezone().replace(tzinfo=None, microsecond=0)

def from_json(line):
    """One session of the session history, or None."""
    try:
        s = json.loads(line)
    except ValueError:
        return None
    start = parse_time(s.get('started_at'))
    if start is None:
        return None
    end = parse_time(s.get('end_time')) or start
    failed = s.get('state') in ('Error', 'Busy') or bool(s.get('error'))
    return {
        'dt': end,
        'direction': s.get('direction', ''),
        'address': s.get('remote') or 'unknown',
        'status': 'ERR' if failed else 'OK',
        'error': s.get('error', '') if failed else '',
        'r_files': s.get('files_received', 0),
        'r_bytes': s.get('bytes_received', 0),
        's_files': s.get('files_sent', 0),
        's_bytes': s.get('bytes_sent', 0),
        'duration': max(0.0, (end - start).total_seconds()),
    }

def from_text(line):
    """One SESSION line of the old session log or the main log, or None."""
    match = LOG_PATTERN.match(line)
    if not match:
        return None
    data = match.groupdict()
    return {
        'dt': datetime.strptime(f"{data['date']} {data['time']}", '%Y/%m/%d %H:%M:%S'),
        'direction': data['direction'],
        'address': data['address'],
        'status': data['status'],
        'error': '',
        'r_files': int(data['r_files']),
        'r_bytes': int(data['r_bytes']),
        's_files': int(data['s_files']),
        's_bytes': int(data['s_bytes']),
        'duration': parse_duration(data['duration']),
    }

def format_bytes(size):
    power = 2**10
    n = 0
    power_labels = {0 : '', 1: 'K', 2: 'M', 3: 'G', 4: 'T'}
    while size > power:
        size /= power
        n += 1
    return f"{size:.2f} {power_labels[n]}B"

def get_todays_holiday(country_code):
    """Fetches today's holiday from the date.nager.at API."""
    today = datetime.now()
    api_url = f"https://date.nager.at/api/v3/PublicHolidays/{today.year}/{country_code}"
    try:
        # Use a short timeout to avoid delaying the script
        with urllib.request.urlopen(api_url, timeout=2) as response:
            if response.status == 200:
                holidays = json.loads(response.read())
                today_str = today.strftime('%Y-%m-%d')
                for holiday in holidays:
                    if holiday.get('date') == today_str:
                        return holiday.get('name')
    except Exception:
        # Silently fail if the API is unreachable or there's an error
        return None
    return None

def yaml_scalar(value):
    """A plain YAML scalar: without its comment and quotes."""
    value = re.sub(r'\s+#.*$', '', value).strip()
    if len(value) >= 2 and value[0] == value[-1] and value[0] in '"\'':
        value = value[1:-1]
    return value

def yaml_keys(path, section=None):
    """The scalar keys at the top of a YAML file, or of one of its top-level
    sections: enough of YAML for momail's settings, without a YAML parser."""
    keys, inside, indent = {}, section is None, None
    with open(path, encoding='utf-8') as f:
        for line in f:
            if not line.strip() or line.lstrip().startswith('#'):
                continue
            depth = len(line) - len(line.lstrip(' '))
            m = re.match(r'^\s*([A-Za-z_][\w-]*):(.*)$', line.rstrip('\n'))
            if depth == 0:
                if section is not None:
                    inside = bool(m) and m.group(1) == section
                    indent = None
                    continue
            if not inside or not m:
                continue
            if section is not None:
                if indent is None:
                    indent = depth
                if depth != indent:
                    continue
            elif depth != 0:
                continue
            keys[m.group(1)] = yaml_scalar(m.group(2))
    return keys

# Where the history was looked for before -c: a momail started from here.
OLD_DEFAULT = './run/logs/sessions.jsonl'

def config_places():
    """Where momail looks for its configuration when none is given with -c."""
    for env in ('MOMAIL_CONFIG', 'FTN_CONFIG'):
        if os.environ.get(env):
            return [os.environ[env]]
    places = ['config.yaml']
    if os.name == 'nt':
        if os.environ.get('APPDATA'):
            places.append(os.path.join(os.environ['APPDATA'], 'ftn', 'node.yaml'))
        return places
    xdg = os.environ.get('XDG_CONFIG_HOME') or os.path.join(os.path.expanduser('~'), '.config')
    return places + [os.path.join(xdg, 'ftn', 'node.yaml'), '/etc/ftn/node.yaml']

def history_from_config(path):
    """The session history momail keeps, as its configuration says: momail's
    own config.yaml, or a node.yaml (the mailer section). session_history,
    or sessions.jsonl beside log_file (momail.log by default)."""
    try:
        top = yaml_keys(path)
    except OSError as e:
        sys.exit(f"Error: {path}: {e.strerror}")
    is_node = 'node' in top
    keys = yaml_keys(path, 'mailer') if is_node else top
    history = keys.get('session_history', '')
    if history == 'off':
        sys.exit(f"Error: {path} turns the session history off (session_history: off).")
    if not history:
        history = os.path.join(os.path.dirname(keys.get('log_file') or 'momail.log'), 'sessions.jsonl')
    return history

def main():
    parser = argparse.ArgumentParser(
        description="Analyze momail's sessions.",
        epilog='Without a file or -c, the configuration is found as momail finds it: '
               'MOMAIL_CONFIG, FTN_CONFIG, config.yaml here, then the node configuration '
               '(~/.config/ftn/node.yaml, /etc/ftn/node.yaml); without one, ' + OLD_DEFAULT + '.')
    parser.add_argument('logfile', nargs='?',
                        help="momail's session history (sessions.jsonl, next to the log by default); "
                             'an old session.log or the main log also works')
    parser.add_argument('-c', '--config',
                        help="momail's configuration or the node's node.yaml, to find the session history")
    parser.add_argument('--hours', type=int, default=24, help='Analyze last N hours (default: 24)')
    # Add country argument for holiday check, default to Kazakhstan based on user context
    parser.add_argument('--country', type=str, help='Country code for holiday lookup (e.g., US, GB, KZ)')
    args = parser.parse_args()

    if args.logfile and args.config:
        parser.error('give a file or -c, not both')
    if not args.logfile:
        config = args.config
        if not config:
            config = next((p for p in config_places() if os.path.exists(p)), None)
        if config:
            args.logfile = history_from_config(config)
        elif os.path.exists(OLD_DEFAULT):
            args.logfile = OLD_DEFAULT
        else:
            parser.error('no configuration found: give one with -c, or the session history file')

    try:
        with open(args.logfile, 'r') as f:
            lines = f.readlines()
    except FileNotFoundError:
        print(f"Error: File '{args.logfile}' not found.")
        sys.exit(1)

    # --- Holiday Check ---
    if args.country:
        holiday_name = get_todays_holiday(args.country)
        if holiday_name:
            print(f"By the way, today is {holiday_name}!\n")

    parsed_entries = []
    for line in lines:
        line = line.strip()
        entry = from_json(line) if line.startswith('{') else from_text(line)
        if entry:
            parsed_entries.append(entry)

    if not parsed_entries:
        print("No valid session entries found in log.")
        sys.exit(0)
    parsed_entries.sort(key=lambda e: e['dt'])

    # Determine the analysis window based on the last entry in the log
    last_entry_time = parsed_entries[-1]['dt']
    cutoff_time = last_entry_time - timedelta(hours=args.hours)

    filtered_entries = [e for e in parsed_entries if e['dt'] >= cutoff_time]

    if not filtered_entries:
        print(f"No entries found in the last {args.hours} hours (relative to last log entry: {last_entry_time}).")
        sys.exit(0)

    # --- Aggregation ---
    width = 72
    total_sessions = len(filtered_entries)
    by_direction = defaultdict(int)
    by_status = defaultdict(int)
    total_r_bytes = 0
    total_s_bytes = 0
    link_stats = defaultdict(lambda: {'count': 0, 'err': 0, 'r_bytes': 0, 's_bytes': 0, 'duration': 0})
    errors = defaultdict(int)  # (address, reason) -> times

    for e in filtered_entries:
        by_direction[e['direction']] += 1
        by_status[e['status']] += 1
        total_r_bytes += e['r_bytes']
        total_s_bytes += e['s_bytes']
        
        ls = link_stats[e['address']]
        ls['count'] += 1
        if e['status'] != 'OK':
            ls['err'] += 1
            if e['error']:
                errors[(e['address'], e['error'])] += 1
        ls['r_bytes'] += e['r_bytes']
        ls['s_bytes'] += e['s_bytes']
        ls['duration'] += e['duration']


    # --- Output ---
    print(f"\n Mailer's statistics")
    print(f" Totals for {args.hours} hours (ending {last_entry_time})")
    print("=" * width)
    print(f"Total Sessions: {total_sessions}")
    print(f"  Incoming:     {by_direction['IN']:<5}  Success: {by_status['OK']}")
    print(f"  Outgoing:     {by_direction['OUT']:<5}  Errors:  {by_status['ERR']}")
    print("-" * width)
    print(f"Traffic:")
    print(f"  Received:     {format_bytes(total_r_bytes)}")
    print(f"  Sent:         {format_bytes(total_s_bytes)}")
    print(f"\n Link summary:")
    print("=" * width)
    
    print(f"{'Address':<22} | {'Sess':<4} | {'Err':<3} | {'Recv':<10} | {'Sent':<10} | {'Avg Time':<8}")
    print("-" * width)
    for addr, stats in sorted(link_stats.items(), key=lambda x: x[1]['count'], reverse=True):
        avg_time = stats['duration'] / stats['count'] if stats['count'] > 0 else 0
        print(f"{addr:<22} | {stats['count']:<4} | {stats['err']:<3} | {format_bytes(stats['r_bytes']):<10} | {format_bytes(stats['s_bytes']):<10} | {avg_time:.2f}s")
    print("=" * width)

    if errors:
        print(f"\n Why sessions failed:")
        print("=" * width)
        for (addr, reason), n in sorted(errors.items(), key=lambda x: -x[1]):
            print(f"{addr:<22} | {n:>3}x | {reason}")
        print("=" * width)

    print(f"\n Graph (X - Failed; # - Succeeded)")
    print("=" * width)
    
    addr_width = 18
    graph_width = width - addr_width - 3
    
    start_time = cutoff_time
    end_time = last_entry_time
    duration_sec = (end_time - start_time).total_seconds()
    if duration_sec <= 0: duration_sec = 1
    
    sec_per_col = duration_sec / graph_width
    
    # Prepare data rows
    link_rows = defaultdict(lambda: [' '] * graph_width)
    
    for e in filtered_entries:
        addr = e['address']
        offset = (e['dt'] - start_time).total_seconds()
        col = int(offset / sec_per_col)
        if col < 0: col = 0
        if col >= graph_width: col = graph_width - 1
        
        char = '#' if e['status'] == 'OK' else 'X'
        if link_rows[addr][col] != 'X': # Error takes precedence
            link_rows[addr][col] = char

    # Build Ruler
    ruler = [' '] * graph_width
    t = start_time.replace(minute=0, second=0, microsecond=0)
    if t < start_time: t += timedelta(hours=1)
        
    duration_hours = (end_time - start_time).total_seconds() / 3600
    hour_step = 1
    if duration_hours > 12:
        hour_step = 4
    elif duration_hours > 6:
        hour_step = 2

    while t <= end_time:
        if t.hour % hour_step == 0:
            offset = (t - start_time).total_seconds()
            col = int(offset / sec_per_col)
            if 0 <= col < graph_width - 1:
                if ruler[col] == ' ' and ruler[col+1] == ' ':
                    h = t.strftime("%H")
                    ruler[col] = h[0]
                    ruler[col+1] = h[1]
        t += timedelta(hours=1)
        
    print(f"{'Address':<{addr_width}} | {''.join(ruler)}")
    print("-" * width)
    
    for addr, _ in sorted(link_stats.items(), key=lambda x: x[1]['count'], reverse=True):
        row = "".join(link_rows[addr])
        print(f"{addr:<{addr_width}} | {row}")
    
    print("-" * width)
    print(f"Range: {start_time.strftime('%Y-%m-%d %H:%M')} - {end_time.strftime('%H:%M')}")
    print("=" * width)
    print(f"\n")

if __name__ == "__main__":
    main()
