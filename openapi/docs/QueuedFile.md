# QueuedFile

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**Name** | Pointer to **string** |  | [optional] 
**Path** | Pointer to **string** |  | [optional] 
**Size** | Pointer to **int64** |  | [optional] 
**Missing** | Pointer to **bool** |  | [optional] 
**Kind** | Pointer to **string** |  | [optional] 
**Flavor** | Pointer to **string** |  | [optional] 
**After** | Pointer to **string** | What happens to the file once the remote confirms it. | [optional] 
**Source** | Pointer to **string** | The bundle or flow file that lists it. | [optional] 

## Methods

### NewQueuedFile

`func NewQueuedFile() *QueuedFile`

NewQueuedFile instantiates a new QueuedFile object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewQueuedFileWithDefaults

`func NewQueuedFileWithDefaults() *QueuedFile`

NewQueuedFileWithDefaults instantiates a new QueuedFile object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetName

`func (o *QueuedFile) GetName() string`

GetName returns the Name field if non-nil, zero value otherwise.

### GetNameOk

`func (o *QueuedFile) GetNameOk() (*string, bool)`

GetNameOk returns a tuple with the Name field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetName

`func (o *QueuedFile) SetName(v string)`

SetName sets Name field to given value.

### HasName

`func (o *QueuedFile) HasName() bool`

HasName returns a boolean if a field has been set.

### GetPath

`func (o *QueuedFile) GetPath() string`

GetPath returns the Path field if non-nil, zero value otherwise.

### GetPathOk

`func (o *QueuedFile) GetPathOk() (*string, bool)`

GetPathOk returns a tuple with the Path field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetPath

`func (o *QueuedFile) SetPath(v string)`

SetPath sets Path field to given value.

### HasPath

`func (o *QueuedFile) HasPath() bool`

HasPath returns a boolean if a field has been set.

### GetSize

`func (o *QueuedFile) GetSize() int64`

GetSize returns the Size field if non-nil, zero value otherwise.

### GetSizeOk

`func (o *QueuedFile) GetSizeOk() (*int64, bool)`

GetSizeOk returns a tuple with the Size field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetSize

`func (o *QueuedFile) SetSize(v int64)`

SetSize sets Size field to given value.

### HasSize

`func (o *QueuedFile) HasSize() bool`

HasSize returns a boolean if a field has been set.

### GetMissing

`func (o *QueuedFile) GetMissing() bool`

GetMissing returns the Missing field if non-nil, zero value otherwise.

### GetMissingOk

`func (o *QueuedFile) GetMissingOk() (*bool, bool)`

GetMissingOk returns a tuple with the Missing field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetMissing

`func (o *QueuedFile) SetMissing(v bool)`

SetMissing sets Missing field to given value.

### HasMissing

`func (o *QueuedFile) HasMissing() bool`

HasMissing returns a boolean if a field has been set.

### GetKind

`func (o *QueuedFile) GetKind() string`

GetKind returns the Kind field if non-nil, zero value otherwise.

### GetKindOk

`func (o *QueuedFile) GetKindOk() (*string, bool)`

GetKindOk returns a tuple with the Kind field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetKind

`func (o *QueuedFile) SetKind(v string)`

SetKind sets Kind field to given value.

### HasKind

`func (o *QueuedFile) HasKind() bool`

HasKind returns a boolean if a field has been set.

### GetFlavor

`func (o *QueuedFile) GetFlavor() string`

GetFlavor returns the Flavor field if non-nil, zero value otherwise.

### GetFlavorOk

`func (o *QueuedFile) GetFlavorOk() (*string, bool)`

GetFlavorOk returns a tuple with the Flavor field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetFlavor

`func (o *QueuedFile) SetFlavor(v string)`

SetFlavor sets Flavor field to given value.

### HasFlavor

`func (o *QueuedFile) HasFlavor() bool`

HasFlavor returns a boolean if a field has been set.

### GetAfter

`func (o *QueuedFile) GetAfter() string`

GetAfter returns the After field if non-nil, zero value otherwise.

### GetAfterOk

`func (o *QueuedFile) GetAfterOk() (*string, bool)`

GetAfterOk returns a tuple with the After field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetAfter

`func (o *QueuedFile) SetAfter(v string)`

SetAfter sets After field to given value.

### HasAfter

`func (o *QueuedFile) HasAfter() bool`

HasAfter returns a boolean if a field has been set.

### GetSource

`func (o *QueuedFile) GetSource() string`

GetSource returns the Source field if non-nil, zero value otherwise.

### GetSourceOk

`func (o *QueuedFile) GetSourceOk() (*string, bool)`

GetSourceOk returns a tuple with the Source field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetSource

`func (o *QueuedFile) SetSource(v string)`

SetSource sets Source field to given value.

### HasSource

`func (o *QueuedFile) HasSource() bool`

HasSource returns a boolean if a field has been set.


[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


