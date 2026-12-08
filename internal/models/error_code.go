package models

// ErrorCode identifies a stable application-level result code.
type ErrorCode int32

const (
	CodeSuccess              ErrorCode = 0
	CodeInvalidParams        ErrorCode = 1000
	CodeForbidden            ErrorCode = 1003
	CodeAccessTokenExpired   ErrorCode = 1004
	CodeUserRegistrationFail ErrorCode = 2001
	CodeUserLoginFail        ErrorCode = 2002
	CodeServerError          ErrorCode = 5000
	CodeFileUploadFail       ErrorCode = 3001
	CodeFileDownloadFail     ErrorCode = 3002
	CodeFileAlreadyUploaded  ErrorCode = 3003
)

// Message returns the public description associated with an error code.
func (code ErrorCode) Message() string {
	switch code {
	case CodeSuccess:
		return "Success"
	case CodeInvalidParams:
		return "Invalid parameters"
	case CodeForbidden:
		return "Forbidden"
	case CodeAccessTokenExpired:
		return "Access token expired"
	case CodeUserRegistrationFail:
		return "User registration failed"
	case CodeUserLoginFail:
		return "User login failed"
	case CodeServerError:
		return "Server error"
	case CodeFileUploadFail:
		return "File upload failed"
	case CodeFileDownloadFail:
		return "File downLoad failed"
	case CodeFileAlreadyUploaded:
		return "File already uploaded"
	default:
		return "Unknown error"
	}
}
