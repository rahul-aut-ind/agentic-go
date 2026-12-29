package domain

type (
	Customer struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Plus bool   `json:"plus"`
	}

	Staff struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
)

func (c Customer) String() string {
	if c.Plus {
		return c.Name + ", a BlipKart Plus member"
	}
	return c.Name + ", who is not a BlipKart Plus member"
}
