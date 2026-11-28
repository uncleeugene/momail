# LinkInfo

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**Address** | Pointer to **string** |  | [optional] 
**Host** | Pointer to **string** |  | [optional] 
**HasPassword** | Pointer to **bool** |  | [optional] 
**LookupMethod** | Pointer to **string** |  | [optional] 
**WorkingTime** | Pointer to **string** |  | [optional] 
**Active** | Pointer to **bool** |  | [optional] 
**Stats** | Pointer to [**NodeStat**](NodeStat.md) |  | [optional] 
**Queue** | Pointer to [**QueueEntry**](QueueEntry.md) |  | [optional] 

## Methods

### NewLinkInfo

`func NewLinkInfo() *LinkInfo`

NewLinkInfo instantiates a new LinkInfo object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewLinkInfoWithDefaults

`func NewLinkInfoWithDefaults() *LinkInfo`

NewLinkInfoWithDefaults instantiates a new LinkInfo object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetAddress

`func (o *LinkInfo) GetAddress() string`

GetAddress returns the Address field if non-nil, zero value otherwise.

### GetAddressOk

`func (o *LinkInfo) GetAddressOk() (*string, bool)`

GetAddressOk returns a tuple with the Address field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetAddress

`func (o *LinkInfo) SetAddress(v string)`

SetAddress sets Address field to given value.

### HasAddress

`func (o *LinkInfo) HasAddress() bool`

HasAddress returns a boolean if a field has been set.

### GetHost

`func (o *LinkInfo) GetHost() string`

GetHost returns the Host field if non-nil, zero value otherwise.

### GetHostOk

`func (o *LinkInfo) GetHostOk() (*string, bool)`

GetHostOk returns a tuple with the Host field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetHost

`func (o *LinkInfo) SetHost(v string)`

SetHost sets Host field to given value.

### HasHost

`func (o *LinkInfo) HasHost() bool`

HasHost returns a boolean if a field has been set.

### GetHasPassword

`func (o *LinkInfo) GetHasPassword() bool`

GetHasPassword returns the HasPassword field if non-nil, zero value otherwise.

### GetHasPasswordOk

`func (o *LinkInfo) GetHasPasswordOk() (*bool, bool)`

GetHasPasswordOk returns a tuple with the HasPassword field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetHasPassword

`func (o *LinkInfo) SetHasPassword(v bool)`

SetHasPassword sets HasPassword field to given value.

### HasHasPassword

`func (o *LinkInfo) HasHasPassword() bool`

HasHasPassword returns a boolean if a field has been set.

### GetLookupMethod

`func (o *LinkInfo) GetLookupMethod() string`

GetLookupMethod returns the LookupMethod field if non-nil, zero value otherwise.

### GetLookupMethodOk

`func (o *LinkInfo) GetLookupMethodOk() (*string, bool)`

GetLookupMethodOk returns a tuple with the LookupMethod field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetLookupMethod

`func (o *LinkInfo) SetLookupMethod(v string)`

SetLookupMethod sets LookupMethod field to given value.

### HasLookupMethod

`func (o *LinkInfo) HasLookupMethod() bool`

HasLookupMethod returns a boolean if a field has been set.

### GetWorkingTime

`func (o *LinkInfo) GetWorkingTime() string`

GetWorkingTime returns the WorkingTime field if non-nil, zero value otherwise.

### GetWorkingTimeOk

`func (o *LinkInfo) GetWorkingTimeOk() (*string, bool)`

GetWorkingTimeOk returns a tuple with the WorkingTime field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetWorkingTime

`func (o *LinkInfo) SetWorkingTime(v string)`

SetWorkingTime sets WorkingTime field to given value.

### HasWorkingTime

`func (o *LinkInfo) HasWorkingTime() bool`

HasWorkingTime returns a boolean if a field has been set.

### GetActive

`func (o *LinkInfo) GetActive() bool`

GetActive returns the Active field if non-nil, zero value otherwise.

### GetActiveOk

`func (o *LinkInfo) GetActiveOk() (*bool, bool)`

GetActiveOk returns a tuple with the Active field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetActive

`func (o *LinkInfo) SetActive(v bool)`

SetActive sets Active field to given value.

### HasActive

`func (o *LinkInfo) HasActive() bool`

HasActive returns a boolean if a field has been set.

### GetStats

`func (o *LinkInfo) GetStats() NodeStat`

GetStats returns the Stats field if non-nil, zero value otherwise.

### GetStatsOk

`func (o *LinkInfo) GetStatsOk() (*NodeStat, bool)`

GetStatsOk returns a tuple with the Stats field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetStats

`func (o *LinkInfo) SetStats(v NodeStat)`

SetStats sets Stats field to given value.

### HasStats

`func (o *LinkInfo) HasStats() bool`

HasStats returns a boolean if a field has been set.

### GetQueue

`func (o *LinkInfo) GetQueue() QueueEntry`

GetQueue returns the Queue field if non-nil, zero value otherwise.

### GetQueueOk

`func (o *LinkInfo) GetQueueOk() (*QueueEntry, bool)`

GetQueueOk returns a tuple with the Queue field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetQueue

`func (o *LinkInfo) SetQueue(v QueueEntry)`

SetQueue sets Queue field to given value.

### HasQueue

`func (o *LinkInfo) HasQueue() bool`

HasQueue returns a boolean if a field has been set.


[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


