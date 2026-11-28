# SessionPage

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**Total** | Pointer to **int32** | Matching sessions in all pages. | [optional] 
**Offset** | Pointer to **int32** |  | [optional] 
**Sessions** | Pointer to [**[]SessionInfo**](SessionInfo.md) |  | [optional] 

## Methods

### NewSessionPage

`func NewSessionPage() *SessionPage`

NewSessionPage instantiates a new SessionPage object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewSessionPageWithDefaults

`func NewSessionPageWithDefaults() *SessionPage`

NewSessionPageWithDefaults instantiates a new SessionPage object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetTotal

`func (o *SessionPage) GetTotal() int32`

GetTotal returns the Total field if non-nil, zero value otherwise.

### GetTotalOk

`func (o *SessionPage) GetTotalOk() (*int32, bool)`

GetTotalOk returns a tuple with the Total field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetTotal

`func (o *SessionPage) SetTotal(v int32)`

SetTotal sets Total field to given value.

### HasTotal

`func (o *SessionPage) HasTotal() bool`

HasTotal returns a boolean if a field has been set.

### GetOffset

`func (o *SessionPage) GetOffset() int32`

GetOffset returns the Offset field if non-nil, zero value otherwise.

### GetOffsetOk

`func (o *SessionPage) GetOffsetOk() (*int32, bool)`

GetOffsetOk returns a tuple with the Offset field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetOffset

`func (o *SessionPage) SetOffset(v int32)`

SetOffset sets Offset field to given value.

### HasOffset

`func (o *SessionPage) HasOffset() bool`

HasOffset returns a boolean if a field has been set.

### GetSessions

`func (o *SessionPage) GetSessions() []SessionInfo`

GetSessions returns the Sessions field if non-nil, zero value otherwise.

### GetSessionsOk

`func (o *SessionPage) GetSessionsOk() (*[]SessionInfo, bool)`

GetSessionsOk returns a tuple with the Sessions field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetSessions

`func (o *SessionPage) SetSessions(v []SessionInfo)`

SetSessions sets Sessions field to given value.

### HasSessions

`func (o *SessionPage) HasSessions() bool`

HasSessions returns a boolean if a field has been set.


[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


