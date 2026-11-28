# AuthInfo

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**AuthRequired** | Pointer to **bool** |  | [optional] 

## Methods

### NewAuthInfo

`func NewAuthInfo() *AuthInfo`

NewAuthInfo instantiates a new AuthInfo object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewAuthInfoWithDefaults

`func NewAuthInfoWithDefaults() *AuthInfo`

NewAuthInfoWithDefaults instantiates a new AuthInfo object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetAuthRequired

`func (o *AuthInfo) GetAuthRequired() bool`

GetAuthRequired returns the AuthRequired field if non-nil, zero value otherwise.

### GetAuthRequiredOk

`func (o *AuthInfo) GetAuthRequiredOk() (*bool, bool)`

GetAuthRequiredOk returns a tuple with the AuthRequired field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetAuthRequired

`func (o *AuthInfo) SetAuthRequired(v bool)`

SetAuthRequired sets AuthRequired field to given value.

### HasAuthRequired

`func (o *AuthInfo) HasAuthRequired() bool`

HasAuthRequired returns a boolean if a field has been set.


[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


