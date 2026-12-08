package models

type RegisterUserParams struct {
	Name     string `json:"name" `
	Account  string `json:"account" binding:"required"`
	Password string `json:"pwd" binding:"required"`
}
type LoginUserParams struct {
	Account    string `json:"account" binding:"required"`
	Password   string `json:"pwd" binding:"required"`
	LoginType  int8   `json:"login_type" binding:"required"`
	ClientType string `json:"client_type" binding:"required"`
	ClientInfo string `json:"client_info"  `
}
