# DiskInfo

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**Dirs** | Pointer to **[]string** | Configured directories on this file system. | [optional] 
**Free** | Pointer to **int64** |  | [optional] 
**Total** | Pointer to **int64** |  | [optional] 

## Methods

### NewDiskInfo

`func NewDiskInfo() *DiskInfo`

NewDiskInfo instantiates a new DiskInfo object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewDiskInfoWithDefaults

`func NewDiskInfoWithDefaults() *DiskInfo`

NewDiskInfoWithDefaults instantiates a new DiskInfo object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetDirs

`func (o *DiskInfo) GetDirs() []string`

GetDirs returns the Dirs field if non-nil, zero value otherwise.

### GetDirsOk

`func (o *DiskInfo) GetDirsOk() (*[]string, bool)`

GetDirsOk returns a tuple with the Dirs field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetDirs

`func (o *DiskInfo) SetDirs(v []string)`

SetDirs sets Dirs field to given value.

### HasDirs

`func (o *DiskInfo) HasDirs() bool`

HasDirs returns a boolean if a field has been set.

### GetFree

`func (o *DiskInfo) GetFree() int64`

GetFree returns the Free field if non-nil, zero value otherwise.

### GetFreeOk

`func (o *DiskInfo) GetFreeOk() (*int64, bool)`

GetFreeOk returns a tuple with the Free field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetFree

`func (o *DiskInfo) SetFree(v int64)`

SetFree sets Free field to given value.

### HasFree

`func (o *DiskInfo) HasFree() bool`

HasFree returns a boolean if a field has been set.

### GetTotal

`func (o *DiskInfo) GetTotal() int64`

GetTotal returns the Total field if non-nil, zero value otherwise.

### GetTotalOk

`func (o *DiskInfo) GetTotalOk() (*int64, bool)`

GetTotalOk returns a tuple with the Total field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetTotal

`func (o *DiskInfo) SetTotal(v int64)`

SetTotal sets Total field to given value.

### HasTotal

`func (o *DiskInfo) HasTotal() bool`

HasTotal returns a boolean if a field has been set.


[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


