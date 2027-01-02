package engine

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHaversineDistanceKm(t *testing.T) {
	// 相同坐标距离为 0
	require.InDelta(t, 0.0, HaversineDistanceKm(30.6570, 104.0660, 30.6570, 104.0660), 0.001)

	// 同一经度下纬度差 0.1 度约为 11.12 km
	dist := HaversineDistanceKm(30.6570, 104.0660, 30.7570, 104.0660)
	require.InDelta(t, 11.119, dist, 0.05)
}

func TestEvaluateGeo(t *testing.T) {
	const (
		baseLat = 30.6570
		baseLng = 104.0660
	)

	testCases := []struct {
		name         string
		input        GeoInput
		wantCross    bool
		wantStep     string
		wantBufferKm float64
	}{
		{
			name: "Step0_缺少扫码省份不误判",
			input: GeoInput{
				TargetProvince: "四川省",
			},
			wantCross: false,
			wantStep:  GeoStepNoScanLocation,
		},
		{
			name: "Step1_特殊码报备省份跨省豁免",
			input: GeoInput{
				ScanProvince:          "广东省",
				ScanCity:              "深圳市",
				SpecialReportProvince: "广东省",
				TargetProvince:        "四川省",
				TargetCity:            "成都市",
			},
			wantCross: false,
			wantStep:  GeoStepSpecialReportExempt,
		},
		{
			name: "Step2_跨省无报备硬拦截",
			input: GeoInput{
				ScanProvince:          "重庆市",
				ScanCity:              "重庆市",
				SpecialReportProvince: "广东省",
				TargetProvince:        "四川省",
				TargetCity:            "成都市",
			},
			wantCross: true,
			wantStep:  GeoStepCrossProvince,
		},
		{
			name: "Step3_省市区完全匹配放行",
			input: GeoInput{
				ScanProvince:   "四川省",
				ScanCity:       "成都市",
				ScanDistrict:   "武侯区",
				TargetProvince: "四川省",
				TargetCity:     "成都市",
				TargetDistrict: "武侯区",
			},
			wantCross: false,
			wantStep:  GeoStepAdminMatch,
		},
		{
			name: "Step4_GOOD市场5km内跨区缓冲放行(约3.34km)",
			input: GeoInput{
				ScanProvince:   "四川省",
				ScanCity:       "成都市",
				ScanDistrict:   "锦江区",
				ScanLat:        baseLat + 0.03,
				ScanLng:        baseLng,
				HasScanGPS:     true,
				TargetProvince: "四川省",
				TargetCity:     "成都市",
				TargetDistrict: "武侯区",
				TargetLat:      baseLat,
				TargetLng:      baseLng,
				HasTargetGPS:   true,
				MarketLevel:    MarketLevelGood,
			},
			wantCross:    false,
			wantStep:     GeoStepGPSBufferPass,
			wantBufferKm: 5.0,
		},
		{
			name: "Step5_GOOD市场超5km判定省内窜货(约7.78km)",
			input: GeoInput{
				ScanProvince:   "四川省",
				ScanCity:       "成都市",
				ScanDistrict:   "双流区",
				ScanLat:        baseLat + 0.07,
				ScanLng:        baseLng,
				HasScanGPS:     true,
				TargetProvince: "四川省",
				TargetCity:     "成都市",
				TargetDistrict: "武侯区",
				TargetLat:      baseLat,
				TargetLng:      baseLng,
				HasTargetGPS:   true,
				MarketLevel:    MarketLevelGood,
			},
			wantCross:    true,
			wantStep:     GeoStepIntraProvinceCross,
			wantBufferKm: 5.0,
		},
		{
			name: "Step4_NORMAL市场10km内缓冲放行(约7.78km)",
			input: GeoInput{
				ScanProvince:   "四川省",
				ScanCity:       "成都市",
				ScanDistrict:   "双流区",
				ScanLat:        baseLat + 0.07,
				ScanLng:        baseLng,
				HasScanGPS:     true,
				TargetProvince: "四川省",
				TargetCity:     "成都市",
				TargetDistrict: "武侯区",
				TargetLat:      baseLat,
				TargetLng:      baseLng,
				HasTargetGPS:   true,
				MarketLevel:    MarketLevelNormal,
			},
			wantCross:    false,
			wantStep:     GeoStepGPSBufferPass,
			wantBufferKm: 10.0,
		},
		{
			name: "Step4_POOR市场15km内缓冲放行(约12.23km)",
			input: GeoInput{
				ScanProvince:   "四川省",
				ScanCity:       "眉山市",
				ScanDistrict:   "仁寿县",
				ScanLat:        baseLat + 0.11,
				ScanLng:        baseLng,
				HasScanGPS:     true,
				TargetProvince: "四川省",
				TargetCity:     "成都市",
				TargetDistrict: "武侯区",
				TargetLat:      baseLat,
				TargetLng:      baseLng,
				HasTargetGPS:   true,
				MarketLevel:    MarketLevelPoor,
			},
			wantCross:    false,
			wantStep:     GeoStepGPSBufferPass,
			wantBufferKm: 15.0,
		},
		{
			name: "Step5_POOR市场超15km判定省内窜货(约22.24km)",
			input: GeoInput{
				ScanProvince:   "四川省",
				ScanCity:       "德阳市",
				ScanDistrict:   "广汉市",
				ScanLat:        baseLat + 0.20,
				ScanLng:        baseLng,
				HasScanGPS:     true,
				TargetProvince: "四川省",
				TargetCity:     "成都市",
				TargetDistrict: "武侯区",
				TargetLat:      baseLat,
				TargetLng:      baseLng,
				HasTargetGPS:   true,
				MarketLevel:    MarketLevelPoor,
			},
			wantCross:    true,
			wantStep:     GeoStepIntraProvinceCross,
			wantBufferKm: 15.0,
		},
		{
			name: "Step5_同省跨区无GPS坐标判定省内窜货",
			input: GeoInput{
				ScanProvince:   "四川省",
				ScanCity:       "绵阳市",
				ScanDistrict:   "涪城区",
				HasScanGPS:     false,
				TargetProvince: "四川省",
				TargetCity:     "成都市",
				TargetDistrict: "武侯区",
				HasTargetGPS:   true,
				MarketLevel:    MarketLevelNormal,
			},
			wantCross:    true,
			wantStep:     GeoStepIntraProvinceCross,
			wantBufferKm: 10.0,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			res := EvaluateGeo(tc.input)
			require.Equal(t, tc.wantCross, res.IsCrossRegion, "reason: %s", res.Reason)
			require.Equal(t, tc.wantStep, res.Step)
			if tc.wantBufferKm > 0 {
				require.Equal(t, tc.wantBufferKm, res.BufferKm)
			}
		})
	}
}
