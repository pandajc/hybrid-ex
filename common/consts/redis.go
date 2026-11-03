package consts

const (
	RedisKeyOrderBookSnapshot = "order_book_snapshot"
	RedisKeyOrder             = "ex:order:{%d}"
	// ex:bal:{address} map[token:amount]
	// settle_bal, settle_frozen,
	RedisKeyBalance = "ex:bal:{%s}"
)
