package webmodel

// RulesetResposta é um perfil que o usuário pode escolher para formatar.
type RulesetResposta struct {
	ID     string `json:"id"`
	Slug   string `json:"slug"`
	Versao int    `json:"versao"`
	Nome   string `json:"nome"`
	Fonte  string `json:"fonte"`
}
