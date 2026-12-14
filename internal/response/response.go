// Package response is the JSON envelope every API endpoint answers with.
package response

import (
	"encoding/json"
	"net/http"

	"tast/internal/consts"
)

type Response struct {
	Code    int    `json:"code"`
	Status  string `json:"status"`
	Message string `json:"message,omitempty"`
	Errors  any    `json:"errors,omitempty"`
	Data    any    `json:"data,omitempty"`
	Meta    any    `json:"meta,omitempty"`
}

// MetaData is the meta block for paginated lists.
type MetaData struct {
	Page       int64 `json:"page"`
	Limit      int64 `json:"limit"`
	TotalPage  int64 `json:"total_page"`
	TotalCount int64 `json:"total_count"`
}

// New starts a response; Status follows the code (< 400 success, else failed).
func New(code int) *Response {
	status := consts.StatusSuccess
	if code >= http.StatusBadRequest {
		status = consts.StatusFailed
	}
	return &Response{Code: code, Status: status}
}

func (r *Response) WithMessage(m string) *Response { r.Message = m; return r }
func (r *Response) WithData(v any) *Response       { r.Data = v; return r }
func (r *Response) WithErrors(v any) *Response     { r.Errors = v; return r }
func (r *Response) WithMeta(v any) *Response       { r.Meta = v; return r }

func (r *Response) Write(w http.ResponseWriter) {
	w.Header().Set(consts.HeaderContentType, consts.ContentTypeJSON)
	w.WriteHeader(r.Code)
	_ = json.NewEncoder(w).Encode(r)
}

func NewMetaData(page, limit int, totalCount int64) MetaData {
	totalPage := int64(0)
	if limit > 0 {
		totalPage = (totalCount + int64(limit) - 1) / int64(limit)
	}
	return MetaData{Page: int64(page), Limit: int64(limit), TotalPage: totalPage, TotalCount: totalCount}
}
