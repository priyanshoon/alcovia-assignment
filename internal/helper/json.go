package helper

import (
	"encoding/json"
	"log"
	"net/http"
)

type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type successEnvelope struct {
	OK   bool `json:"ok"`
	Data any  `json:"data"`
}

type errorEnvelope struct {
	OK    bool      `json:"ok"`
	Error ErrorBody `json:"error"`
}

func RespondWithJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	body, err := json.Marshal(payload)
	if err != nil {
		log.Printf("marshal response: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	w.WriteHeader(status)
	if _, err := w.Write(body); err != nil {
		log.Printf("write response: %v", err)
	}
}

func RespondWithData(w http.ResponseWriter, status int, data any) {
	RespondWithJSON(w, status, successEnvelope{OK: true, Data: data})
}

func RespondWithError(w http.ResponseWriter, status int, code, message string) {
	if status >= http.StatusInternalServerError {
		log.Printf("responding %d %s: %s", status, code, message)
	}
	RespondWithJSON(w, status, errorEnvelope{
		OK:    false,
		Error: ErrorBody{Code: code, Message: message},
	})
}
