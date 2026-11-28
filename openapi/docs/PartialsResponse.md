# PartialsResponse

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**TimeoutHours** | Pointer to **int32** | stale_partial_timeout; negative when cleanup is off. | [optional] 
**Partials** | Pointer to [**[]PartialFile**](PartialFile.md) |  | [optional] 

## Methods

### NewPartialsResponse

`func NewPartialsResponse() *PartialsResponse`

NewPartialsResponse instantiates a new PartialsResponse object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewPartialsResponseWithDefaults

`func NewPartialsResponseWithDefaults() *PartialsResponse`

NewPartialsResponseWithDefaults instantiates a new PartialsResponse object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetTimeoutHours

`func (o *PartialsResponse) GetTimeoutHours() int32`

GetTimeoutHours returns the TimeoutHours field if non-nil, zero value otherwise.

### GetTimeoutHoursOk

`func (o *PartialsResponse) GetTimeoutHoursOk() (*int32, bool)`

GetTimeoutHoursOk returns a tuple with the TimeoutHours field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetTimeoutHours

`func (o *PartialsResponse) SetTimeoutHours(v int32)`

SetTimeoutHours sets TimeoutHours field to given value.

### HasTimeoutHours

`func (o *PartialsResponse) HasTimeoutHours() bool`

HasTimeoutHours returns a boolean if a field has been set.

### GetPartials

`func (o *PartialsResponse) GetPartials() []PartialFile`

GetPartials returns the Partials field if non-nil, zero value otherwise.

### GetPartialsOk

`func (o *PartialsResponse) GetPartialsOk() (*[]PartialFile, bool)`

GetPartialsOk returns a tuple with the Partials field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetPartials

`func (o *PartialsResponse) SetPartials(v []PartialFile)`

SetPartials sets Partials field to given value.

### HasPartials

`func (o *PartialsResponse) HasPartials() bool`

HasPartials returns a boolean if a field has been set.


[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


