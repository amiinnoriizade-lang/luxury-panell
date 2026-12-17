package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
)

func decodeJSON(w http.ResponseWriter,r *http.Request,dst any)bool{
	r.Body=http.MaxBytesReader(w,r.Body,1<<20)
	dec:=json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err:=dec.Decode(dst);err!=nil{writeError(w,http.StatusBadRequest,"invalid_json");return false}
	if dec.Decode(&struct{}{})==nil{writeError(w,http.StatusBadRequest,"invalid_json");return false}
	return true
}
func writeError(w http.ResponseWriter,status int,code string){writeJSON(w,status,map[string]string{"error":code})}
func normalizedScope(scope string)string{return strings.TrimSpace(scope)}
