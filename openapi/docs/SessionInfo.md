# SessionInfo

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**Id** | Pointer to **string** |  | [optional] 
**Remote** | Pointer to **string** |  | [optional] 
**Direction** | Pointer to **string** |  | [optional] 
**State** | Pointer to **string** |  | [optional] 
**CurrentFile** | Pointer to **string** |  | [optional] 
**FilePos** | Pointer to **int64** |  | [optional] 
**FileSize** | Pointer to **int64** |  | [optional] 
**StartedAt** | Pointer to **time.Time** |  | [optional] 
**EndTime** | Pointer to **time.Time** |  | [optional] 
**Error** | Pointer to **string** | Why the session failed; empty when it did not. | [optional] 
**Secure** | Pointer to **bool** | Authenticated by password. | [optional] 
**FilesSent** | Pointer to **int32** |  | [optional] 
**BytesSent** | Pointer to **int64** |  | [optional] 
**FilesReceived** | Pointer to **int32** |  | [optional] 
**BytesReceived** | Pointer to **int64** |  | [optional] 
**Imported** | Pointer to **bool** | Taken over from the session log (no security or error details). | [optional] 

## Methods

### NewSessionInfo

`func NewSessionInfo() *SessionInfo`

NewSessionInfo instantiates a new SessionInfo object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewSessionInfoWithDefaults

`func NewSessionInfoWithDefaults() *SessionInfo`

NewSessionInfoWithDefaults instantiates a new SessionInfo object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetId

`func (o *SessionInfo) GetId() string`

GetId returns the Id field if non-nil, zero value otherwise.

### GetIdOk

`func (o *SessionInfo) GetIdOk() (*string, bool)`

GetIdOk returns a tuple with the Id field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetId

`func (o *SessionInfo) SetId(v string)`

SetId sets Id field to given value.

### HasId

`func (o *SessionInfo) HasId() bool`

HasId returns a boolean if a field has been set.

### GetRemote

`func (o *SessionInfo) GetRemote() string`

GetRemote returns the Remote field if non-nil, zero value otherwise.

### GetRemoteOk

`func (o *SessionInfo) GetRemoteOk() (*string, bool)`

GetRemoteOk returns a tuple with the Remote field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetRemote

`func (o *SessionInfo) SetRemote(v string)`

SetRemote sets Remote field to given value.

### HasRemote

`func (o *SessionInfo) HasRemote() bool`

HasRemote returns a boolean if a field has been set.

### GetDirection

`func (o *SessionInfo) GetDirection() string`

GetDirection returns the Direction field if non-nil, zero value otherwise.

### GetDirectionOk

`func (o *SessionInfo) GetDirectionOk() (*string, bool)`

GetDirectionOk returns a tuple with the Direction field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetDirection

`func (o *SessionInfo) SetDirection(v string)`

SetDirection sets Direction field to given value.

### HasDirection

`func (o *SessionInfo) HasDirection() bool`

HasDirection returns a boolean if a field has been set.

### GetState

`func (o *SessionInfo) GetState() string`

GetState returns the State field if non-nil, zero value otherwise.

### GetStateOk

`func (o *SessionInfo) GetStateOk() (*string, bool)`

GetStateOk returns a tuple with the State field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetState

`func (o *SessionInfo) SetState(v string)`

SetState sets State field to given value.

### HasState

`func (o *SessionInfo) HasState() bool`

HasState returns a boolean if a field has been set.

### GetCurrentFile

`func (o *SessionInfo) GetCurrentFile() string`

GetCurrentFile returns the CurrentFile field if non-nil, zero value otherwise.

### GetCurrentFileOk

`func (o *SessionInfo) GetCurrentFileOk() (*string, bool)`

GetCurrentFileOk returns a tuple with the CurrentFile field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetCurrentFile

`func (o *SessionInfo) SetCurrentFile(v string)`

SetCurrentFile sets CurrentFile field to given value.

### HasCurrentFile

`func (o *SessionInfo) HasCurrentFile() bool`

HasCurrentFile returns a boolean if a field has been set.

### GetFilePos

`func (o *SessionInfo) GetFilePos() int64`

GetFilePos returns the FilePos field if non-nil, zero value otherwise.

### GetFilePosOk

`func (o *SessionInfo) GetFilePosOk() (*int64, bool)`

GetFilePosOk returns a tuple with the FilePos field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetFilePos

`func (o *SessionInfo) SetFilePos(v int64)`

SetFilePos sets FilePos field to given value.

### HasFilePos

`func (o *SessionInfo) HasFilePos() bool`

HasFilePos returns a boolean if a field has been set.

### GetFileSize

`func (o *SessionInfo) GetFileSize() int64`

GetFileSize returns the FileSize field if non-nil, zero value otherwise.

### GetFileSizeOk

`func (o *SessionInfo) GetFileSizeOk() (*int64, bool)`

GetFileSizeOk returns a tuple with the FileSize field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetFileSize

`func (o *SessionInfo) SetFileSize(v int64)`

SetFileSize sets FileSize field to given value.

### HasFileSize

`func (o *SessionInfo) HasFileSize() bool`

HasFileSize returns a boolean if a field has been set.

### GetStartedAt

`func (o *SessionInfo) GetStartedAt() time.Time`

GetStartedAt returns the StartedAt field if non-nil, zero value otherwise.

### GetStartedAtOk

`func (o *SessionInfo) GetStartedAtOk() (*time.Time, bool)`

GetStartedAtOk returns a tuple with the StartedAt field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetStartedAt

`func (o *SessionInfo) SetStartedAt(v time.Time)`

SetStartedAt sets StartedAt field to given value.

### HasStartedAt

`func (o *SessionInfo) HasStartedAt() bool`

HasStartedAt returns a boolean if a field has been set.

### GetEndTime

`func (o *SessionInfo) GetEndTime() time.Time`

GetEndTime returns the EndTime field if non-nil, zero value otherwise.

### GetEndTimeOk

`func (o *SessionInfo) GetEndTimeOk() (*time.Time, bool)`

GetEndTimeOk returns a tuple with the EndTime field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetEndTime

`func (o *SessionInfo) SetEndTime(v time.Time)`

SetEndTime sets EndTime field to given value.

### HasEndTime

`func (o *SessionInfo) HasEndTime() bool`

HasEndTime returns a boolean if a field has been set.

### GetError

`func (o *SessionInfo) GetError() string`

GetError returns the Error field if non-nil, zero value otherwise.

### GetErrorOk

`func (o *SessionInfo) GetErrorOk() (*string, bool)`

GetErrorOk returns a tuple with the Error field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetError

`func (o *SessionInfo) SetError(v string)`

SetError sets Error field to given value.

### HasError

`func (o *SessionInfo) HasError() bool`

HasError returns a boolean if a field has been set.

### GetSecure

`func (o *SessionInfo) GetSecure() bool`

GetSecure returns the Secure field if non-nil, zero value otherwise.

### GetSecureOk

`func (o *SessionInfo) GetSecureOk() (*bool, bool)`

GetSecureOk returns a tuple with the Secure field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetSecure

`func (o *SessionInfo) SetSecure(v bool)`

SetSecure sets Secure field to given value.

### HasSecure

`func (o *SessionInfo) HasSecure() bool`

HasSecure returns a boolean if a field has been set.

### GetFilesSent

`func (o *SessionInfo) GetFilesSent() int32`

GetFilesSent returns the FilesSent field if non-nil, zero value otherwise.

### GetFilesSentOk

`func (o *SessionInfo) GetFilesSentOk() (*int32, bool)`

GetFilesSentOk returns a tuple with the FilesSent field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetFilesSent

`func (o *SessionInfo) SetFilesSent(v int32)`

SetFilesSent sets FilesSent field to given value.

### HasFilesSent

`func (o *SessionInfo) HasFilesSent() bool`

HasFilesSent returns a boolean if a field has been set.

### GetBytesSent

`func (o *SessionInfo) GetBytesSent() int64`

GetBytesSent returns the BytesSent field if non-nil, zero value otherwise.

### GetBytesSentOk

`func (o *SessionInfo) GetBytesSentOk() (*int64, bool)`

GetBytesSentOk returns a tuple with the BytesSent field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetBytesSent

`func (o *SessionInfo) SetBytesSent(v int64)`

SetBytesSent sets BytesSent field to given value.

### HasBytesSent

`func (o *SessionInfo) HasBytesSent() bool`

HasBytesSent returns a boolean if a field has been set.

### GetFilesReceived

`func (o *SessionInfo) GetFilesReceived() int32`

GetFilesReceived returns the FilesReceived field if non-nil, zero value otherwise.

### GetFilesReceivedOk

`func (o *SessionInfo) GetFilesReceivedOk() (*int32, bool)`

GetFilesReceivedOk returns a tuple with the FilesReceived field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetFilesReceived

`func (o *SessionInfo) SetFilesReceived(v int32)`

SetFilesReceived sets FilesReceived field to given value.

### HasFilesReceived

`func (o *SessionInfo) HasFilesReceived() bool`

HasFilesReceived returns a boolean if a field has been set.

### GetBytesReceived

`func (o *SessionInfo) GetBytesReceived() int64`

GetBytesReceived returns the BytesReceived field if non-nil, zero value otherwise.

### GetBytesReceivedOk

`func (o *SessionInfo) GetBytesReceivedOk() (*int64, bool)`

GetBytesReceivedOk returns a tuple with the BytesReceived field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetBytesReceived

`func (o *SessionInfo) SetBytesReceived(v int64)`

SetBytesReceived sets BytesReceived field to given value.

### HasBytesReceived

`func (o *SessionInfo) HasBytesReceived() bool`

HasBytesReceived returns a boolean if a field has been set.

### GetImported

`func (o *SessionInfo) GetImported() bool`

GetImported returns the Imported field if non-nil, zero value otherwise.

### GetImportedOk

`func (o *SessionInfo) GetImportedOk() (*bool, bool)`

GetImportedOk returns a tuple with the Imported field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetImported

`func (o *SessionInfo) SetImported(v bool)`

SetImported sets Imported field to given value.

### HasImported

`func (o *SessionInfo) HasImported() bool`

HasImported returns a boolean if a field has been set.


[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


