package model

const SchemaVersion = 1

type Event struct {
	SchemaVersion                                                   int
	BeforeHash, AfterHash                                           string
	ID                                                              int64
	Session, Hook, Tool, CallID, Path, Detail, Status, Cwd, Version string
	Before, After, Gap, Time, Repo, Commit, Branch                  string
}
