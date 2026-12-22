package domain

type Dataset string

const (
	DatasetLive Dataset = "LIVE"
	DatasetDemo Dataset = "DEMO"
)

type SourceKind string

const (
	SourceObserved  SourceKind = "OBSERVED"
	SourceDerived   SourceKind = "DERIVED"
	SourceSimulated SourceKind = "SIMULATED"
)

type Quality string

const (
	QualityValid   Quality = "VALID"
	QualityStale   Quality = "STALE"
	QualityMissing Quality = "MISSING"
	QualityInvalid Quality = "INVALID"
)

type Metric string

const (
	MetricPM25          Metric = "pm25"
	MetricPM10          Metric = "pm10"
	MetricCO            Metric = "co"
	MetricNO            Metric = "no"
	MetricNO2           Metric = "no2"
	MetricNOx           Metric = "nox"
	MetricO3            Metric = "o3"
	MetricSO2           Metric = "so2"
	MetricTemperature   Metric = "temperature"
	MetricHumidity      Metric = "humidity"
	MetricWindSpeed     Metric = "wind_speed"
	MetricWindDirection Metric = "wind_direction"
	MetricNoise         Metric = "noise"
	MetricAQI           Metric = "aqi"
)

type Unit string

const (
	UnitMicrogramPerCubicMeter Unit = "ug/m3"
	UnitPPB                    Unit = "ppb"
	UnitCelsius                Unit = "degC"
	UnitPercent                Unit = "percent"
	UnitMetersPerSecond        Unit = "m/s"
	UnitDegrees                Unit = "deg"
	UnitDBA                    Unit = "dBA"
	UnitIndex                  Unit = "index"
)

func (m Metric) CanonicalUnit() (Unit, bool) {

	switch m {

	case MetricPM25, MetricPM10,
		MetricCO, MetricNO, MetricNO2,
		MetricO3, MetricSO2:

		return UnitMicrogramPerCubicMeter, true

	case MetricNOx:
		return UnitPPB, true

	case MetricTemperature:
		return UnitCelsius, true

	case MetricHumidity:
		return UnitPercent, true

	case MetricWindSpeed:
		return UnitMetersPerSecond, true

	case MetricWindDirection:
		return UnitDegrees, true

	case MetricNoise:
		return UnitDBA, true

	case MetricAQI:
		return UnitIndex, true

	default:
		return "", false
	}
}

func (m Metric) IsRawMetric() bool {

	_, exists := m.CanonicalUnit()

	return exists && m != MetricAQI
}
