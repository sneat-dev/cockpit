package dbo4cockpit

// PortfolioRepository identifies the shared source. Access is checked on every load.
type PortfolioRepository struct {
	RepositoryID string `firestore:"repositoryId" json:"repositoryId"`
	Org          string `firestore:"org" json:"org"`
	Repo         string `firestore:"repo" json:"repo"`
}
