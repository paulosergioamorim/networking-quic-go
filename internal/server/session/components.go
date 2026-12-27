package session

import (
	"net/http"
)

// loginPage is what login.html shows besides its two forms.
type loginPage struct {
	LoginError, RegisterError string
}

// rejectLogin answers an unknown user and a wrong password alike.
func rejectLogin(w http.ResponseWriter) {
	views.RenderStatus(w, http.StatusUnauthorized, "login.html", loginPage{LoginError: "Usuário ou senha inválidos."})
}
