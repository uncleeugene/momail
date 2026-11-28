# LoadedNodelist

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**Path** | Pointer to **string** |  | [optional] 
**Modified** | Pointer to **time.Time** |  | [optional] 
**Nodes** | Pointer to **int32** |  | [optional] 

## Methods

### NewLoadedNodelist

`func NewLoadedNodelist() *LoadedNodelist`

NewLoadedNodelist instantiates a new LoadedNodelist object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewLoadedNodelistWithDefaults

`func NewLoadedNodelistWithDefaults() *LoadedNodelist`

NewLoadedNodelistWithDefaults instantiates a new LoadedNodelist object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetPath

`func (o *LoadedNodelist) GetPath() string`

GetPath returns the Path field if non-nil, zero value otherwise.

### GetPathOk

`func (o *LoadedNodelist) GetPathOk() (*string, bool)`

GetPathOk returns a tuple with the Path field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetPath

`func (o *LoadedNodelist) SetPath(v string)`

SetPath sets Path field to given value.

### HasPath

`func (o *LoadedNodelist) HasPath() bool`

HasPath returns a boolean if a field has been set.

### GetModified

`func (o *LoadedNodelist) GetModified() time.Time`

GetModified returns the Modified field if non-nil, zero value otherwise.

### GetModifiedOk

`func (o *LoadedNodelist) GetModifiedOk() (*time.Time, bool)`

GetModifiedOk returns a tuple with the Modified field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetModified

`func (o *LoadedNodelist) SetModified(v time.Time)`

SetModified sets Modified field to given value.

### HasModified

`func (o *LoadedNodelist) HasModified() bool`

HasModified returns a boolean if a field has been set.

### GetNodes

`func (o *LoadedNodelist) GetNodes() int32`

GetNodes returns the Nodes field if non-nil, zero value otherwise.

### GetNodesOk

`func (o *LoadedNodelist) GetNodesOk() (*int32, bool)`

GetNodesOk returns a tuple with the Nodes field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetNodes

`func (o *LoadedNodelist) SetNodes(v int32)`

SetNodes sets Nodes field to given value.

### HasNodes

`func (o *LoadedNodelist) HasNodes() bool`

HasNodes returns a boolean if a field has been set.


[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


