package main

import "github.com/scottkw/portty/internal/sftptab"

type EditorApp struct {
	Name    string `json:"name"`
	Chosen  bool   `json:"chosen"`
	Missing bool   `json:"missing"`
	Copies  int    `json:"copies"`
	Bytes   int64  `json:"bytes"`
	Error   string `json:"error"`
}

var defaultAppFunc = defaultTextApp

var terminals []string

func editsText(string) (string, bool)         { return "", false }
func editorAppFile() string                   { return "" }
func (a *App) SFTPEditorApp() EditorApp       { return EditorApp{} }
func (a *App) ChooseSFTPEditorApp() EditorApp { return EditorApp{} }
func (a *App) ResetSFTPEditorApp() EditorApp  { return EditorApp{} }

var _ sftptab.MacApp
