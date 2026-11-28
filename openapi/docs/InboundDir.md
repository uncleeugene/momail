# InboundDir

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**Name** | Pointer to **string** |  | [optional] 
**Path** | Pointer to **string** |  | [optional] 
**Files** | Pointer to **int32** |  | [optional] 
**Bytes** | Pointer to **int64** |  | [optional] 
**Oldest** | Pointer to **time.Time** | Arrival of the oldest waiting file. | [optional] 

## Methods

### NewInboundDir

`func NewInboundDir() *InboundDir`

NewInboundDir instantiates a new InboundDir object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewInboundDirWithDefaults

`func NewInboundDirWithDefaults() *InboundDir`

NewInboundDirWithDefaults instantiates a new InboundDir object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetName

`func (o *InboundDir) GetName() string`

GetName returns the Name field if non-nil, zero value otherwise.

### GetNameOk

`func (o *InboundDir) GetNameOk() (*string, bool)`

GetNameOk returns a tuple with the Name field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetName

`func (o *InboundDir) SetName(v string)`

SetName sets Name field to given value.

### HasName

`func (o *InboundDir) HasName() bool`

HasName returns a boolean if a field has been set.

### GetPath

`func (o *InboundDir) GetPath() string`

GetPath returns the Path field if non-nil, zero value otherwise.

### GetPathOk

`func (o *InboundDir) GetPathOk() (*string, bool)`

GetPathOk returns a tuple with the Path field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetPath

`func (o *InboundDir) SetPath(v string)`

SetPath sets Path field to given value.

### HasPath

`func (o *InboundDir) HasPath() bool`

HasPath returns a boolean if a field has been set.

### GetFiles

`func (o *InboundDir) GetFiles() int32`

GetFiles returns the Files field if non-nil, zero value otherwise.

### GetFilesOk

`func (o *InboundDir) GetFilesOk() (*int32, bool)`

GetFilesOk returns a tuple with the Files field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetFiles

`func (o *InboundDir) SetFiles(v int32)`

SetFiles sets Files field to given value.

### HasFiles

`func (o *InboundDir) HasFiles() bool`

HasFiles returns a boolean if a field has been set.

### GetBytes

`func (o *InboundDir) GetBytes() int64`

GetBytes returns the Bytes field if non-nil, zero value otherwise.

### GetBytesOk

`func (o *InboundDir) GetBytesOk() (*int64, bool)`

GetBytesOk returns a tuple with the Bytes field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetBytes

`func (o *InboundDir) SetBytes(v int64)`

SetBytes sets Bytes field to given value.

### HasBytes

`func (o *InboundDir) HasBytes() bool`

HasBytes returns a boolean if a field has been set.

### GetOldest

`func (o *InboundDir) GetOldest() time.Time`

GetOldest returns the Oldest field if non-nil, zero value otherwise.

### GetOldestOk

`func (o *InboundDir) GetOldestOk() (*time.Time, bool)`

GetOldestOk returns a tuple with the Oldest field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetOldest

`func (o *InboundDir) SetOldest(v time.Time)`

SetOldest sets Oldest field to given value.

### HasOldest

`func (o *InboundDir) HasOldest() bool`

HasOldest returns a boolean if a field has been set.


[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


