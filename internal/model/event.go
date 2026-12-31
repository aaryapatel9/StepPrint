package model

type Event struct {
	BeforeHash, AfterHash                                           string
	ID                                                              int64
	Session, Hook, Tool, CallID, Path, Detail, Status, Cwd, Version string
	Before, After, Gap, Time, Repo, Commit, Branch                  string
}
