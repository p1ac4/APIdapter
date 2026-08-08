package adapter

import (
	"encoding/json"
	"net/http"
)

type APIError struct {
	Status  int
	Message string
	Type    string
	Code    string
}

func (e *APIError) Error() string {
	return e.Message
}

func writeAPIError(w http.ResponseWriter, apiErr *APIError) {
	if apiErr == nil {
		apiErr = &APIError{
			Status:  http.StatusInternalServerError,
			Message: "internal adapter error",
			Type:    "adapter_error",
			Code:    "internal_error",
		}
	}
	if apiErr.Status == 0 {
		apiErr.Status = http.StatusInternalServerError
	}
	body := struct {
		Error struct {
			Message string `json:"message"`
			Type    string `json:"type"`
			Code    string `json:"code"`
		} `json:"error"`
	}{}
	body.Error.Message = apiErr.Message
	body.Error.Type = apiErr.Type
	body.Error.Code = apiErr.Code

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(apiErr.Status)
	_ = json.NewEncoder(w).Encode(body)
}

func invalidRequest(code, message string) *APIError {
	return &APIError{
		Status:  http.StatusBadRequest,
		Message: message,
		Type:    "invalid_request_error",
		Code:    code,
	}
}
