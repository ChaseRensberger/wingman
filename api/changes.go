package api

type ClientEvent struct {
	Type string `json:"type" enum:"sync.ready,session.created,session.updated,session.deleted,session.status,permission.requested,permission.resolved,question.pending,question.resolved,project.created,project.updated,project.deleted,agent.updated,provider.updated,config.updated"`
	ID   string `json:"id,omitempty"`
}
