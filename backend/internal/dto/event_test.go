package dto

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDecimalAmountJSONAndFormatting(t *testing.T) {
	t.Parallel()

	type payload struct {
		Price DecimalAmount `json:"price"`
	}

	t.Run("accepts integer, decimal float, zero, and quoted decimal string", func(t *testing.T) {
		var p payload

		require.NoError(t, json.Unmarshal([]byte(`{"price":0}`), &p))
		require.Equal(t, int64(0), p.Price.Cents)
		require.Equal(t, "0.00", p.Price.String())

		require.NoError(t, json.Unmarshal([]byte(`{"price":1500}`), &p))
		require.Equal(t, int64(150000), p.Price.Cents)
		require.Equal(t, "1500.00", p.Price.String())

		require.NoError(t, json.Unmarshal([]byte(`{"price":1500.5}`), &p))
		require.Equal(t, int64(150050), p.Price.Cents)
		require.Equal(t, "1500.50", p.Price.String())

		require.NoError(t, json.Unmarshal([]byte(`{"price":"2750.25"}`), &p))
		require.Equal(t, int64(275025), p.Price.Cents)
		require.Equal(t, "2750.25", p.Price.String())

		encoded, err := json.Marshal(p)
		require.NoError(t, err)
		require.JSONEq(t, `{"price":"2750.25"}`, string(encoded))
	})

	t.Run("accepts max NUMERIC(12,2) boundary and rejects invalid signs/overflow", func(t *testing.T) {
		var p payload

		require.NoError(t, json.Unmarshal([]byte(`{"price":"9999999999.99"}`), &p))
		require.Equal(t, MaxNumeric12_2Cents, p.Price.Cents)
		require.Equal(t, "9999999999.99", p.Price.String())

		require.Error(t, json.Unmarshal([]byte(`{"price":"10000000000.00"}`), &p))
		require.Error(t, json.Unmarshal([]byte(`{"price":"++10"}`), &p))
		require.Error(t, json.Unmarshal([]byte(`{"price":"10.+5"}`), &p))
	})

	t.Run("rejects negative, >2 decimals, scientific notation, and null", func(t *testing.T) {
		var p payload

		require.Error(t, json.Unmarshal([]byte(`{"price":-10}`), &p))
		require.Error(t, json.Unmarshal([]byte(`{"price":10.125}`), &p))
		require.Error(t, json.Unmarshal([]byte(`{"price":1e3}`), &p))
		require.Error(t, json.Unmarshal([]byte(`{"price":null}`), &p))
		require.Error(t, json.Unmarshal([]byte(`{"price":"abc"}`), &p))
	})
}
