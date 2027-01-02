package engine

import (
	"fmt"
	"math"
	"strings"
)

// 与 entities.market_level 的 CHECK 约束严格对齐
const (
	MarketLevelGood   = "GOOD"
	MarketLevelNormal = "NORMAL"
	MarketLevelPoor   = "POOR"
)

// 五步防窜货裁决步骤标识，用于写入 decision_trace
const (
	GeoStepNoScanLocation      = "STEP0_NO_SCAN_LOCATION"
	GeoStepSpecialReportExempt = "STEP1_SPECIAL_REPORT_EXEMPT"
	GeoStepCrossProvince       = "STEP2_CROSS_PROVINCE"
	GeoStepAdminMatch          = "STEP3_ADMIN_MATCH"
	GeoStepGPSBufferPass       = "STEP4_GPS_BUFFER_PASS"
	GeoStepIntraProvinceCross  = "STEP5_INTRA_PROVINCE_CROSS"
)

const earthRadiusKm = 6371.0

type GeoInput struct {
	// 扫码端位置信息
	ScanProvince string
	ScanCity     string
	ScanDistrict string
	ScanLat      float64
	ScanLng      float64
	HasScanGPS   bool

	// 码快照与目标销售区域信息
	SpecialReportProvince string
	TargetProvince        string
	TargetCity            string
	TargetDistrict        string
	TargetLat             float64
	TargetLng             float64
	HasTargetGPS          bool

	// 目标主体市场等级：GOOD(5km) / NORMAL(10km) / POOR(15km)
	MarketLevel string
}

type GeoResult struct {
	IsCrossRegion bool    `json:"is_cross_region"`
	Step          string  `json:"step"`
	Reason        string  `json:"reason"`
	DistanceKm    float64 `json:"distance_km,omitempty"`
	BufferKm      float64 `json:"buffer_km,omitempty"`
}

// BufferRadiusKm 根据市场管控等级返回省内边界缓冲距离（单位：km）
func BufferRadiusKm(marketLevel string) float64 {
	switch strings.ToUpper(strings.TrimSpace(marketLevel)) {
	case MarketLevelGood:
		return 5.0
	case MarketLevelPoor:
		return 15.0
	case MarketLevelNormal:
		return 10.0
	default:
		return 10.0
	}
}

// HaversineDistanceKm 使用 Haversine 公式计算两个经纬度坐标间的地球表面距离（单位：km）
func HaversineDistanceKm(lat1, lng1, lat2, lng2 float64) float64 {
	rad := math.Pi / 180.0
	dLat := (lat2 - lat1) * rad
	dLng := (lng2 - lng1) * rad

	rLat1 := lat1 * rad
	rLat2 := lat2 * rad

	sinHalfLat := math.Sin(dLat / 2)
	sinHalfLng := math.Sin(dLng / 2)

	a := sinHalfLat*sinHalfLat + math.Cos(rLat1)*math.Cos(rLat2)*sinHalfLng*sinHalfLng
	if a > 1.0 {
		a = 1.0
	}
	if a < 0.0 {
		a = 0.0
	}

	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
	return earthRadiusKm * c
}

// EvaluateGeo 执行五步防窜货判定
func EvaluateGeo(in GeoInput) GeoResult {
	scanProv := strings.TrimSpace(in.ScanProvince)
	scanCity := strings.TrimSpace(in.ScanCity)
	scanDist := strings.TrimSpace(in.ScanDistrict)

	specialProv := strings.TrimSpace(in.SpecialReportProvince)
	targetProv := strings.TrimSpace(in.TargetProvince)
	targetCity := strings.TrimSpace(in.TargetCity)
	targetDist := strings.TrimSpace(in.TargetDistrict)

	// 兜底防呆：未获取到扫码省份时不误判窜货
	if scanProv == "" {
		return GeoResult{
			IsCrossRegion: false,
			Step:          GeoStepNoScanLocation,
			Reason:        "scan province is empty, skip cross-region check",
		}
	}

	// Step 1: 特殊码报备豁免（优先级最高）
	if specialProv != "" && scanProv == specialProv {
		return GeoResult{
			IsCrossRegion: false,
			Step:          GeoStepSpecialReportExempt,
			Reason:        fmt.Sprintf("matched special report province %q", specialProv),
		}
	}

	// Step 2: 跨省硬拦截
	if targetProv != "" && scanProv != targetProv {
		return GeoResult{
			IsCrossRegion: true,
			Step:          GeoStepCrossProvince,
			Reason:        fmt.Sprintf("scan province %q != target province %q", scanProv, targetProv),
		}
	}

	// Step 3: 省内行政区划精准匹配
	if isIntraProvinceAdminMatched(scanCity, scanDist, targetCity, targetDist) {
		return GeoResult{
			IsCrossRegion: false,
			Step:          GeoStepAdminMatch,
			Reason:        "matched target administrative region within province",
		}
	}

	// Step 4: 省内边界 Haversine 经纬度缓冲兜底
	bufferKm := BufferRadiusKm(in.MarketLevel)
	if in.HasScanGPS && in.HasTargetGPS {
		distKm := math.Round(HaversineDistanceKm(in.ScanLat, in.ScanLng, in.TargetLat, in.TargetLng)*1000) / 1000
		if distKm <= bufferKm {
			return GeoResult{
				IsCrossRegion: false,
				Step:          GeoStepGPSBufferPass,
				Reason:        fmt.Sprintf("within %.1fkm buffer (actual %.3fkm)", bufferKm, distKm),
				DistanceKm:    distKm,
				BufferKm:      bufferKm,
			}
		}

		// Step 5a: 有 GPS 但超出缓冲半径 -> 省内窜货
		return GeoResult{
			IsCrossRegion: true,
			Step:          GeoStepIntraProvinceCross,
			Reason:        fmt.Sprintf("exceeded %.1fkm buffer (actual %.3fkm)", bufferKm, distKm),
			DistanceKm:    distKm,
			BufferKm:      bufferKm,
		}
	}

	// Step 5b: 同省区划不匹配且无有效 GPS 缓冲依据 -> 省内窜货
	return GeoResult{
		IsCrossRegion: true,
		Step:          GeoStepIntraProvinceCross,
		Reason:        fmt.Sprintf("intra-province mismatch (%s/%s vs %s/%s) without GPS buffer", scanCity, scanDist, targetCity, targetDist),
		BufferKm:      bufferKm,
	}
}

func isIntraProvinceAdminMatched(scanCity, scanDist, targetCity, targetDist string) bool {
	if targetCity == "" {
		return true
	}
	if scanCity != targetCity {
		return false
	}
	if targetDist == "" {
		return true
	}
	return scanDist == targetDist
}
