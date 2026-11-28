# PartialFile

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**Id** | Pointer to **string** | Path relative to temp_inbound; pass it to DELETE. | [optional] 
**Node** | Pointer to **string** |  | [optional] 
**Secure** | Pointer to **bool** |  | [optional] 
**Name** | Pointer to **string** |  | [optional] 
**Size** | Pointer to **int64** |  | [optional] 
**Have** | Pointer to **int64** |  | [optional] 
**Modified** | Pointer to **time.Time** |  | [optional] 
**Expires** | Pointer to **time.Time** |  | [optional] 
**InUse** | Pointer to **bool** |  | [optional] 
**Legacy** | Pointer to **bool** |  | [optional] 

## Methods

### NewPartialFile

`func NewPartialFile() *PartialFile`

NewPartialFile instantiates a new PartialFile object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewPartialFileWithDefaults

`func NewPartialFileWithDefaults() *PartialFile`

NewPartialFileWithDefaults instantiates a new PartialFile object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetId

`func (o *PartialFile) GetId() string`

GetId returns the Id field if non-nil, zero value otherwise.

### GetIdOk

`func (o *PartialFile) GetIdOk() (*string, bool)`

GetIdOk returns a tuple with the Id field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetId

`func (o *PartialFile) SetId(v string)`

SetId sets Id field to given value.

### HasId

`func (o *PartialFile) HasId() bool`

HasId returns a boolean if a field has been set.

### GetNode

`func (o *PartialFile) GetNode() string`

GetNode returns the Node field if non-nil, zero value otherwise.

### GetNodeOk

`func (o *PartialFile) GetNodeOk() (*string, bool)`

GetNodeOk returns a tuple with the Node field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetNode

`func (o *PartialFile) SetNode(v string)`

SetNode sets Node field to given value.

### HasNode

`func (o *PartialFile) HasNode() bool`

HasNode returns a boolean if a field has been set.

### GetSecure

`func (o *PartialFile) GetSecure() bool`

GetSecure returns the Secure field if non-nil, zero value otherwise.

### GetSecureOk

`func (o *PartialFile) GetSecureOk() (*bool, bool)`

GetSecureOk returns a tuple with the Secure field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetSecure

`func (o *PartialFile) SetSecure(v bool)`

SetSecure sets Secure field to given value.

### HasSecure

`func (o *PartialFile) HasSecure() bool`

HasSecure returns a boolean if a field has been set.

### GetName

`func (o *PartialFile) GetName() string`

GetName returns the Name field if non-nil, zero value otherwise.

### GetNameOk

`func (o *PartialFile) GetNameOk() (*string, bool)`

GetNameOk returns a tuple with the Name field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetName

`func (o *PartialFile) SetName(v string)`

SetName sets Name field to given value.

### HasName

`func (o *PartialFile) HasName() bool`

HasName returns a boolean if a field has been set.

### GetSize

`func (o *PartialFile) GetSize() int64`

GetSize returns the Size field if non-nil, zero value otherwise.

### GetSizeOk

`func (o *PartialFile) GetSizeOk() (*int64, bool)`

GetSizeOk returns a tuple with the Size field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetSize

`func (o *PartialFile) SetSize(v int64)`

SetSize sets Size field to given value.

### HasSize

`func (o *PartialFile) HasSize() bool`

HasSize returns a boolean if a field has been set.

### GetHave

`func (o *PartialFile) GetHave() int64`

GetHave returns the Have field if non-nil, zero value otherwise.

### GetHaveOk

`func (o *PartialFile) GetHaveOk() (*int64, bool)`

GetHaveOk returns a tuple with the Have field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetHave

`func (o *PartialFile) SetHave(v int64)`

SetHave sets Have field to given value.

### HasHave

`func (o *PartialFile) HasHave() bool`

HasHave returns a boolean if a field has been set.

### GetModified

`func (o *PartialFile) GetModified() time.Time`

GetModified returns the Modified field if non-nil, zero value otherwise.

### GetModifiedOk

`func (o *PartialFile) GetModifiedOk() (*time.Time, bool)`

GetModifiedOk returns a tuple with the Modified field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetModified

`func (o *PartialFile) SetModified(v time.Time)`

SetModified sets Modified field to given value.

### HasModified

`func (o *PartialFile) HasModified() bool`

HasModified returns a boolean if a field has been set.

### GetExpires

`func (o *PartialFile) GetExpires() time.Time`

GetExpires returns the Expires field if non-nil, zero value otherwise.

### GetExpiresOk

`func (o *PartialFile) GetExpiresOk() (*time.Time, bool)`

GetExpiresOk returns a tuple with the Expires field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetExpires

`func (o *PartialFile) SetExpires(v time.Time)`

SetExpires sets Expires field to given value.

### HasExpires

`func (o *PartialFile) HasExpires() bool`

HasExpires returns a boolean if a field has been set.

### GetInUse

`func (o *PartialFile) GetInUse() bool`

GetInUse returns the InUse field if non-nil, zero value otherwise.

### GetInUseOk

`func (o *PartialFile) GetInUseOk() (*bool, bool)`

GetInUseOk returns a tuple with the InUse field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetInUse

`func (o *PartialFile) SetInUse(v bool)`

SetInUse sets InUse field to given value.

### HasInUse

`func (o *PartialFile) HasInUse() bool`

HasInUse returns a boolean if a field has been set.

### GetLegacy

`func (o *PartialFile) GetLegacy() bool`

GetLegacy returns the Legacy field if non-nil, zero value otherwise.

### GetLegacyOk

`func (o *PartialFile) GetLegacyOk() (*bool, bool)`

GetLegacyOk returns a tuple with the Legacy field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetLegacy

`func (o *PartialFile) SetLegacy(v bool)`

SetLegacy sets Legacy field to given value.

### HasLegacy

`func (o *PartialFile) HasLegacy() bool`

HasLegacy returns a boolean if a field has been set.


[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


