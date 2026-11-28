# HealthReport

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**Checks** | Pointer to [**[]HealthCheck**](HealthCheck.md) |  | [optional] 
**Inbound** | Pointer to [**[]InboundDir**](InboundDir.md) |  | [optional] 
**Disks** | Pointer to [**[]DiskInfo**](DiskInfo.md) |  | [optional] 
**Nodelists** | Pointer to [**[]LoadedNodelist**](LoadedNodelist.md) |  | [optional] 
**Last24h** | Pointer to [**RecentResults**](RecentResults.md) |  | [optional] 
**Partials** | Pointer to **int32** | Number of partial transfers. | [optional] 

## Methods

### NewHealthReport

`func NewHealthReport() *HealthReport`

NewHealthReport instantiates a new HealthReport object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewHealthReportWithDefaults

`func NewHealthReportWithDefaults() *HealthReport`

NewHealthReportWithDefaults instantiates a new HealthReport object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetChecks

`func (o *HealthReport) GetChecks() []HealthCheck`

GetChecks returns the Checks field if non-nil, zero value otherwise.

### GetChecksOk

`func (o *HealthReport) GetChecksOk() (*[]HealthCheck, bool)`

GetChecksOk returns a tuple with the Checks field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetChecks

`func (o *HealthReport) SetChecks(v []HealthCheck)`

SetChecks sets Checks field to given value.

### HasChecks

`func (o *HealthReport) HasChecks() bool`

HasChecks returns a boolean if a field has been set.

### GetInbound

`func (o *HealthReport) GetInbound() []InboundDir`

GetInbound returns the Inbound field if non-nil, zero value otherwise.

### GetInboundOk

`func (o *HealthReport) GetInboundOk() (*[]InboundDir, bool)`

GetInboundOk returns a tuple with the Inbound field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetInbound

`func (o *HealthReport) SetInbound(v []InboundDir)`

SetInbound sets Inbound field to given value.

### HasInbound

`func (o *HealthReport) HasInbound() bool`

HasInbound returns a boolean if a field has been set.

### GetDisks

`func (o *HealthReport) GetDisks() []DiskInfo`

GetDisks returns the Disks field if non-nil, zero value otherwise.

### GetDisksOk

`func (o *HealthReport) GetDisksOk() (*[]DiskInfo, bool)`

GetDisksOk returns a tuple with the Disks field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetDisks

`func (o *HealthReport) SetDisks(v []DiskInfo)`

SetDisks sets Disks field to given value.

### HasDisks

`func (o *HealthReport) HasDisks() bool`

HasDisks returns a boolean if a field has been set.

### GetNodelists

`func (o *HealthReport) GetNodelists() []LoadedNodelist`

GetNodelists returns the Nodelists field if non-nil, zero value otherwise.

### GetNodelistsOk

`func (o *HealthReport) GetNodelistsOk() (*[]LoadedNodelist, bool)`

GetNodelistsOk returns a tuple with the Nodelists field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetNodelists

`func (o *HealthReport) SetNodelists(v []LoadedNodelist)`

SetNodelists sets Nodelists field to given value.

### HasNodelists

`func (o *HealthReport) HasNodelists() bool`

HasNodelists returns a boolean if a field has been set.

### GetLast24h

`func (o *HealthReport) GetLast24h() RecentResults`

GetLast24h returns the Last24h field if non-nil, zero value otherwise.

### GetLast24hOk

`func (o *HealthReport) GetLast24hOk() (*RecentResults, bool)`

GetLast24hOk returns a tuple with the Last24h field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetLast24h

`func (o *HealthReport) SetLast24h(v RecentResults)`

SetLast24h sets Last24h field to given value.

### HasLast24h

`func (o *HealthReport) HasLast24h() bool`

HasLast24h returns a boolean if a field has been set.

### GetPartials

`func (o *HealthReport) GetPartials() int32`

GetPartials returns the Partials field if non-nil, zero value otherwise.

### GetPartialsOk

`func (o *HealthReport) GetPartialsOk() (*int32, bool)`

GetPartialsOk returns a tuple with the Partials field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetPartials

`func (o *HealthReport) SetPartials(v int32)`

SetPartials sets Partials field to given value.

### HasPartials

`func (o *HealthReport) HasPartials() bool`

HasPartials returns a boolean if a field has been set.


[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


