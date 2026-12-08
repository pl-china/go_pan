package models

type CommonResult struct {
	Code ErrorCode `json:"code"`
	Msg  string    `json:"msg,omitempty"`
	Data any       `json:"data,omitempty"`
}

type Header struct {
	Auth   string `header:"Authorization"`
	Origin string `header:"Origin"`
}
