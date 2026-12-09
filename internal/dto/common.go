package dto

// CommonResult 是所有 HTTP 接口统一返回的结果封装。
type CommonResult struct {
	Code ErrorCode `json:"code"`           // 业务错误码。
	Msg  string    `json:"msg,omitempty"`  // 提示信息，成功时通常为 Success。
	Data any       `json:"data,omitempty"` // 业务数据，可为空。
}

// Header 绑定请求头中的通用字段。
type Header struct {
	Auth   string `header:"Authorization"` // Bearer 访问令牌。
	Origin string `header:"Origin"`        // 请求来源。
}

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
