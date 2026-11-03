package snowflake

import "github.com/sony/sonyflake/v2"

func GetDefaultSonyflakeIdGenerator() (*sonyflake.Sonyflake, error) {
	sf, err := sonyflake.New(sonyflake.Settings{})
	if err != nil {
		return nil, err
	}
	return sf, nil
}
