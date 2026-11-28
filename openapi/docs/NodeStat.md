# NodeStat

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**Address** | Pointer to **string** |  | [optional] 
**Sessions** | Pointer to **int32** |  | [optional] 
**LastSuccess** | Pointer to **time.Time** |  | [optional] 
**LastFailure** | Pointer to **time.Time** |  | [optional] 
**LastError** | Pointer to **string** |  | [optional] 
**FailedInARow** | Pointer to **int32** |  | [optional] 
**LastSecure** | Pointer to **bool** |  | [optional] 

## Methods

### NewNodeStat

`func NewNodeStat() *NodeStat`

NewNodeStat instantiates a new NodeStat object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewNodeStatWithDefaults

`func NewNodeStatWithDefaults() *NodeStat`

NewNodeStatWithDefaults instantiates a new NodeStat object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetAddress

`func (o *NodeStat) GetAddress() string`

GetAddress returns the Address field if non-nil, zero value otherwise.

### GetAddressOk

`func (o *NodeStat) GetAddressOk() (*string, bool)`

GetAddressOk returns a tuple with the Address field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetAddress

`func (o *NodeStat) SetAddress(v string)`

SetAddress sets Address field to given value.

### HasAddress

`func (o *NodeStat) HasAddress() bool`

HasAddress returns a boolean if a field has been set.

### GetSessions

`func (o *NodeStat) GetSessions() int32`

GetSessions returns the Sessions field if non-nil, zero value otherwise.

### GetSessionsOk

`func (o *NodeStat) GetSessionsOk() (*int32, bool)`

GetSessionsOk returns a tuple with the Sessions field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetSessions

`func (o *NodeStat) SetSessions(v int32)`

SetSessions sets Sessions field to given value.

### HasSessions

`func (o *NodeStat) HasSessions() bool`

HasSessions returns a boolean if a field has been set.

### GetLastSuccess

`func (o *NodeStat) GetLastSuccess() time.Time`

GetLastSuccess returns the LastSuccess field if non-nil, zero value otherwise.

### GetLastSuccessOk

`func (o *NodeStat) GetLastSuccessOk() (*time.Time, bool)`

GetLastSuccessOk returns a tuple with the LastSuccess field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetLastSuccess

`func (o *NodeStat) SetLastSuccess(v time.Time)`

SetLastSuccess sets LastSuccess field to given value.

### HasLastSuccess

`func (o *NodeStat) HasLastSuccess() bool`

HasLastSuccess returns a boolean if a field has been set.

### GetLastFailure

`func (o *NodeStat) GetLastFailure() time.Time`

GetLastFailure returns the LastFailure field if non-nil, zero value otherwise.

### GetLastFailureOk

`func (o *NodeStat) GetLastFailureOk() (*time.Time, bool)`

GetLastFailureOk returns a tuple with the LastFailure field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetLastFailure

`func (o *NodeStat) SetLastFailure(v time.Time)`

SetLastFailure sets LastFailure field to given value.

### HasLastFailure

`func (o *NodeStat) HasLastFailure() bool`

HasLastFailure returns a boolean if a field has been set.

### GetLastError

`func (o *NodeStat) GetLastError() string`

GetLastError returns the LastError field if non-nil, zero value otherwise.

### GetLastErrorOk

`func (o *NodeStat) GetLastErrorOk() (*string, bool)`

GetLastErrorOk returns a tuple with the LastError field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetLastError

`func (o *NodeStat) SetLastError(v string)`

SetLastError sets LastError field to given value.

### HasLastError

`func (o *NodeStat) HasLastError() bool`

HasLastError returns a boolean if a field has been set.

### GetFailedInARow

`func (o *NodeStat) GetFailedInARow() int32`

GetFailedInARow returns the FailedInARow field if non-nil, zero value otherwise.

### GetFailedInARowOk

`func (o *NodeStat) GetFailedInARowOk() (*int32, bool)`

GetFailedInARowOk returns a tuple with the FailedInARow field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetFailedInARow

`func (o *NodeStat) SetFailedInARow(v int32)`

SetFailedInARow sets FailedInARow field to given value.

### HasFailedInARow

`func (o *NodeStat) HasFailedInARow() bool`

HasFailedInARow returns a boolean if a field has been set.

### GetLastSecure

`func (o *NodeStat) GetLastSecure() bool`

GetLastSecure returns the LastSecure field if non-nil, zero value otherwise.

### GetLastSecureOk

`func (o *NodeStat) GetLastSecureOk() (*bool, bool)`

GetLastSecureOk returns a tuple with the LastSecure field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetLastSecure

`func (o *NodeStat) SetLastSecure(v bool)`

SetLastSecure sets LastSecure field to given value.

### HasLastSecure

`func (o *NodeStat) HasLastSecure() bool`

HasLastSecure returns a boolean if a field has been set.


[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


