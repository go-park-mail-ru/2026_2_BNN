package delivery

//go:generate go tool easyjson -all json.go

type importResult struct {
	ID       string   `json:"id"`
	Warnings []string `json:"warnings"`
}
