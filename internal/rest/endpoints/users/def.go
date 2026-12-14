package users

import "github.com/telark/telark/internal/rest/base"

const (
	userByID base.Endpoint = "users/{id}"

	CreateUser     base.Endpoint = "users"
	GetAllUsers    base.Endpoint = "users"
	GetUserNames   base.Endpoint = "users/names"
	GetUserByID    base.Endpoint = userByID
	PatchUserByID  base.Endpoint = userByID
	DeleteUserByID base.Endpoint = userByID

	// Service-only lookups: a distinct path keeps them off the list route's requirement.
	GetUserByUsername base.Endpoint = "internal/users/by-username/{username}"
	GetUserByEmail    base.Endpoint = "internal/users/by-email/{email}"
	GetUserByIdentity base.Endpoint = "internal/users/by-identity"
)
