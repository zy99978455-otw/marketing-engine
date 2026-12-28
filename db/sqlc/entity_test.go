package db

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"
)

func TestCreateAndGetEntity(t *testing.T) {
	code := fmt.Sprintf("STR_NJ_%d", time.Now().UnixNano())

	arg := CreateEntityParams{
		EntityCode:         code,
		EntityType:         "STORE",
		Name:               "南京新街口烟酒店",
		ParentEntityID:     pgtype.Int8{Valid: false},
		IsSubAccount:       false,
		OrgCode:            "ORG_JS_NJ",
		ProvinceCode:       "320000",
		CityCode:           "320100",
		DistrictCode:       "320102",
		Lat:                pgtype.Float8{Float64: 32.0415, Valid: true},
		Lng:                pgtype.Float8{Float64: 118.7841, Valid: true},
		MarketLevel:        pgtype.Text{String: "GOOD", Valid: true},
		CrossRegionRateBps: 500, // 5%
	}

	created, err := testStore.CreateEntity(context.Background(), arg)
	require.NoError(t, err)
	require.NotZero(t, created.ID)
	require.Equal(t, arg.EntityCode, created.EntityCode)
	require.Equal(t, "ACTIVE", created.Status)

	got, err := testStore.GetEntityByCode(context.Background(), code)
	require.NoError(t, err)
	require.Equal(t, created.ID, got.ID)
	require.Equal(t, created.Name, got.Name)
}

func TestCreateEntityCheckConstraintViolation(t *testing.T) {
	// 故意把 STORE 标记为副号（违反 chk_entities_sub_account 约束）
	arg := CreateEntityParams{
		EntityCode:   fmt.Sprintf("BAD_STR_%d", time.Now().UnixNano()),
		EntityType:   "STORE",
		Name:         "非法副号门店",
		IsSubAccount: true,
		OrgCode:      "ORG_JS_NJ",
		ProvinceCode: "320000",
		CityCode:     "320100",
		DistrictCode: "320102",
	}

	_, err := testStore.CreateEntity(context.Background(), arg)
	require.Error(t, err)
	require.Contains(t, err.Error(), "chk_entities_sub_account")
}
