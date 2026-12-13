package protocols

import "github.com/chaserensberger/wingman/models"

type googleCheckpoint struct {
	token, owner string
	seen         map[string]bool
	safe, resume bool
	hop          int
	previous     models.Usage
}

func (c *googleCheckpoint) remember(token, owner string) {
	if token == "" || c.seen[token] {
		return
	}
	if c.seen == nil {
		c.seen = map[string]bool{}
	}
	c.seen[token] = true
	c.token, c.owner, c.safe = token, owner, true
}

func (c *googleCheckpoint) advance(usage models.Usage) bool {
	if !c.resume || !c.safe || c.hop >= 32 {
		return false
	}
	c.resume, c.safe = false, false
	c.previous = usage
	c.hop++
	return true
}

func (c *googleCheckpoint) combined(u models.Usage) models.Usage {
	if c.hop > 0 && !c.previous.Empty() {
		u.InputTokens = c.previous.InputTokens
		u.CachedInputTokens = c.previous.CachedInputTokens
		u.OutputTokens += c.previous.OutputTokens
		u.ReasoningTokens += c.previous.ReasoningTokens
		u.TotalTokens = u.InputTokens + u.OutputTokens
	}
	return u
}
