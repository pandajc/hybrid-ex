package consts

const (
	TopicOrderCancel = "cancel_order"
	TopicOrderLimit  = "limit_order"
	TopicOrderMarket = "market_order"
)

var MatchOrderTopics = []string{TopicOrderCancel, TopicOrderLimit, TopicOrderMarket}
