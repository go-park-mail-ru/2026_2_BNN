package coderun

//go:generate go tool easyjson -all json.go

type startRequest struct {
	ExpectedBlockVersion int64  `json:"expected_block_version"`
	Stdin                string `json:"stdin"`
}

type runView struct {
	RunID         string `json:"run_id,omitempty"`
	State         string `json:"state"`
	BlockVersion  int64  `json:"block_version"`
	Stdout        string `json:"stdout,omitempty"`
	Stderr        string `json:"stderr,omitempty"`
	CompileOutput string `json:"compile_output,omitempty"`
	TimeSeconds   string `json:"time_seconds,omitempty"`
}

type runError struct {
	Code                string `json:"code"`
	CurrentBlockVersion int64  `json:"current_block_version,omitempty"`
	RetryAfterSeconds   int    `json:"retry_after_seconds,omitempty"`
}

type codeBlock struct {
	Type     string `json:"type"`
	Text     string `json:"text"`
	Language string `json:"language"`
}

type submitRequest struct {
	LanguageID    int    `json:"language_id"`
	SourceCode    []byte `json:"source_code"`
	Stdin         []byte `json:"stdin,omitempty"`
	WallTimeLimit int    `json:"wall_time_limit"`
}

type submitResponse struct {
	Token string `json:"token"`
}

type submissionStatus struct {
	ID int `json:"id"`
}

type submission struct {
	Status        submissionStatus `json:"status"`
	Stdout        []byte           `json:"stdout"`
	Stderr        []byte           `json:"stderr"`
	CompileOutput []byte           `json:"compile_output"`
	Time          string           `json:"time"`
}
