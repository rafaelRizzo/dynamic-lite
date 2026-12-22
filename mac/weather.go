package main

/*
#include <stdlib.h>
#include "native_darwin.h"
*/
import "C"

import (
	"encoding/json"
	"math"
	"unsafe"

	"errors"
	"fmt"
	"github.com/wailsapp/wails/v3/pkg/application"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Clima na Open-Meteo (grátis, sem chave). A cidade é digitada nos Ajustes: sem pedir localização do Mac.

const (
	geocodeAPI   = "https://geocoding-api.open-meteo.com/v1/search"
	forecastAPI  = "https://api.open-meteo.com/v1/forecast"
	weatherTTL   = 20 * time.Minute
	weatherHours = 6
)

type WeatherHour struct {
	Time string  `json:"time"` // "HH:MM" local da cidade
	Temp float64 `json:"temp"`
	Code int     `json:"code"`
	Rain int     `json:"rain"` // chance de chuva, %
	Mm   float64 `json:"mm"`   // chuva prevista na hora
}

type Weather struct {
	City       string        `json:"city"`
	Temp       float64       `json:"temp"`
	Feels      float64       `json:"feels"`
	Code       int           `json:"code"`
	Day        bool          `json:"day"`
	Humidity   int           `json:"humidity"`
	Wind       float64       `json:"wind"` // km/h
	Min        float64       `json:"min"`
	Max        float64       `json:"max"`
	RainChance int           `json:"rainChance"` // maior chance de chuva do dia, %
	RainMm     float64       `json:"rainMm"`     // chuva total prevista no dia
	Hours      []WeatherHour `json:"hours"`
}

type geocodeResponse struct {
	Results []struct {
		Name      string  `json:"name"`
		Admin1    string  `json:"admin1"`
		Country   string  `json:"country"`
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
	} `json:"results"`
}

type forecastResponse struct {
	Current struct {
		Time     string  `json:"time"`
		Temp     float64 `json:"temperature_2m"`
		Feels    float64 `json:"apparent_temperature"`
		Code     int     `json:"weather_code"`
		IsDay    int     `json:"is_day"`
		Humidity int     `json:"relative_humidity_2m"`
		Wind     float64 `json:"wind_speed_10m"`
	} `json:"current"`
	Hourly struct {
		Time []string  `json:"time"`
		Temp []float64 `json:"temperature_2m"`
		Code []int     `json:"weather_code"`
		Rain []int     `json:"precipitation_probability"`
		Mm   []float64 `json:"precipitation"`
	} `json:"hourly"`
	Daily struct {
		Max    []float64 `json:"temperature_2m_max"`
		Min    []float64 `json:"temperature_2m_min"`
		Chance []int     `json:"precipitation_probability_max"`
		Sum    []float64 `json:"precipitation_sum"`
	} `json:"daily"`
}

// toWeather monta a resposta: as próximas horas são as que começam depois do instante atual.
func (f forecastResponse) toWeather(city string) Weather {
	w := Weather{
		City: city, Temp: f.Current.Temp, Feels: f.Current.Feels, Code: f.Current.Code, Day: f.Current.IsDay == 1,
		Humidity: f.Current.Humidity, Wind: f.Current.Wind, Hours: []WeatherHour{},
	}
	if len(f.Daily.Max) > 0 && len(f.Daily.Min) > 0 {
		w.Max, w.Min = f.Daily.Max[0], f.Daily.Min[0]
	}
	if len(f.Daily.Chance) > 0 && len(f.Daily.Sum) > 0 {
		w.RainChance, w.RainMm = f.Daily.Chance[0], f.Daily.Sum[0]
	}
	h := f.Hourly
	for i, t := range h.Time {
		// tempos ISO sem fuso ("2026-12-20T14:00") comparam como texto
		if t <= f.Current.Time || len(w.Hours) == weatherHours || i >= len(h.Temp) || i >= len(h.Code) || i >= len(h.Rain) {
			continue
		}
		hour := WeatherHour{Time: t[strings.IndexByte(t, 'T')+1:], Temp: h.Temp[i], Code: h.Code[i], Rain: h.Rain[i]}
		if i < len(h.Mm) {
			hour.Mm = h.Mm[i]
		}
		w.Hours = append(w.Hours, hour)
	}
	return w
}

var weatherCache struct {
	sync.Mutex
	key  string
	at   time.Time
	data Weather
}

func fetchWeather(name string, lat, lon float64) (Weather, error) {
	var f forecastResponse
	q := url.Values{
		"latitude":      {strconv.FormatFloat(lat, 'f', 4, 64)},
		"longitude":     {strconv.FormatFloat(lon, 'f', 4, 64)},
		"current":       {"temperature_2m,apparent_temperature,weather_code,is_day,relative_humidity_2m,wind_speed_10m"},
		"hourly":        {"temperature_2m,weather_code,precipitation_probability,precipitation"},
		"daily":         {"temperature_2m_max,temperature_2m_min,precipitation_probability_max,precipitation_sum"},
		"timezone":      {"auto"},
		"forecast_days": {"2"},
	}
	if _, err := getJSON(forecastAPI, q, &f); err != nil {
		return Weather{}, err
	}
	return f.toWeather(name), nil
}

type Place struct {
	Label string  `json:"label"`
	Lat   float64 `json:"lat"`
	Lon   float64 `json:"lon"`
}

// WeatherLocate usa a localização do Mac (pede permissão na primeira vez) e devolve a cidade com coordenadas.
// As coordenadas só viram a cidade e a previsão: a Open-Meteo recebe latitude e longitude aproximadas.
func (a *App) WeatherLocate() (Place, error) {
	application.InvokeSync(activateApp) // sem isso o pedido de permissão pode abrir escondido
	raw := C.dlLocate()
	defer C.free(unsafe.Pointer(raw))
	var r struct {
		Lat, Lon float64
		Name     string
		Error    string
	}
	if err := json.Unmarshal([]byte(C.GoString(raw)), &r); err != nil {
		return Place{}, err
	}
	switch r.Error {
	case "":
		return Place{Label: r.Name, Lat: math.Round(r.Lat*100) / 100, Lon: math.Round(r.Lon*100) / 100}, nil
	case "denied":
		return Place{}, errors.New("Sem acesso à localização. Libere em Ajustes do Sistema, Privacidade e Segurança, Serviços de Localização.")
	}
	return Place{}, errors.New("Não consegui descobrir onde você está. Busque a cidade pelo nome.")
}

// WeatherSearch sugere cidades pelo que o usuário digitou (a escolha guarda nome e coordenadas).
func (a *App) WeatherSearch(query string) ([]Place, error) {
	query = strings.TrimSpace(query)
	if utf8.RuneCountInString(query) < 2 {
		return []Place{}, nil
	}
	var geo geocodeResponse
	if _, err := getJSON(geocodeAPI, url.Values{"name": {query}, "count": {"6"}, "language": {"pt"}}, &geo); err != nil {
		return nil, err
	}
	places := []Place{}
	for _, r := range geo.Results {
		label := strings.Join(slices.DeleteFunc([]string{r.Name, r.Admin1, r.Country}, func(s string) bool { return s == "" }), ", ")
		places = append(places, Place{Label: label, Lat: r.Latitude, Lon: r.Longitude})
	}
	return places, nil
}

// WeatherGet usa o cache por 20 min; sem rede, devolve o último resultado da mesma cidade se houver.
func (a *App) WeatherGet() (Weather, error) {
	set := a.currentSettings()
	if set.WeatherCity == "" || (set.WeatherLat == 0 && set.WeatherLon == 0) {
		return Weather{}, errors.New("Escolha a cidade nos Ajustes.")
	}
	key := fmt.Sprintf("%.4f,%.4f", set.WeatherLat, set.WeatherLon)
	weatherCache.Lock()
	defer weatherCache.Unlock()
	same := weatherCache.key == key
	if same && time.Since(weatherCache.at) < weatherTTL {
		return weatherCache.data, nil
	}
	w, err := fetchWeather(set.WeatherCity, set.WeatherLat, set.WeatherLon)
	if err != nil {
		if same {
			return weatherCache.data, nil
		}
		return Weather{}, err
	}
	weatherCache.key, weatherCache.at, weatherCache.data = key, time.Now(), w
	return w, nil
}
