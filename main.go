package main

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"slices"
	"strconv"
	"time"
)

type Stock struct {
	Ticker       string
	Gap          float64
	openingPrice float64
}

func Load(path string) ([]Stock, error) {
	f, err := os.Open(path) //"./opg.csv"

	if err != nil {
		fmt.Println(err)
		return nil, err
	}

	defer f.Close()

	r := csv.NewReader(f)
	rows, err := r.ReadAll()

	if err != nil {
		fmt.Println(err)
		return nil, err
	}

	rows = slices.Delete(rows, 0, 1)

	var stocks []Stock

	for _, row := range rows {
		ticker := row[0]

		gap, err := strconv.ParseFloat(row[1], 64)

		if err != nil {
			continue
		}

		openingPrice, err := strconv.ParseFloat(row[2], 64)

		if err != nil {
			continue
		}

		stocks = append(stocks, Stock{
			Ticker:       ticker,
			Gap:          gap,
			openingPrice: openingPrice,
		})
	}

	return stocks, nil
}

// how much money in the trading account
var accountBalance = 10000.0

// What percentage of that balance I can tolerate losing
var lostTolerance = .02 // %2

// maximun amount i can tolerate losing
var maxlossPerTrade = accountBalance * lostTolerance

// Percentage of the gap i want to take as profit
var profitPercent = .8 // 80%

type Position struct {
	// The price at which to buy or sell
	EntryPrice float64
	// how many shares to buy or sell
	Shares int
	//The price at which to exit and take my profit
	TakeProfitPrice float64
	//The price at which to stop my loss if the stock doesn't go our way
	StopLossPrice float64
	//Expected final profit
	Profit float64
}

func Calculate(gapPercent, openingPrice float64) Position {
	closingPrice := openingPrice / (1 + gapPercent)
	gapValue := closingPrice - openingPrice
	profitFromGap := profitPercent * gapValue

	stopLoss := openingPrice - profitFromGap
	takeProfit := openingPrice + profitFromGap

	shares := int(maxlossPerTrade / math.Abs(stopLoss-openingPrice))

	profit := math.Abs(openingPrice-takeProfit) * float64(shares)
	profit = math.Round(profit*100) / 100

	return Position{
		EntryPrice: math.Round(openingPrice*100) / 100,
		Shares:     shares,

		TakeProfitPrice: math.Round(takeProfit*100) / 100,
		StopLossPrice:   math.Round(stopLoss*100) / 100,
		Profit:          math.Round(profit*100) / 100,
	}
}

type Selection struct {
	Ticker string
	Position
	Article []Article
}

const (
	url          = "https://seeking-alpha.p.rapidapi.com/news/v2/list-by-symbol?size=5&id="
	apiKeyHeader = "x-rapidapi-key"
	apiKey       = "17d9a50a54msh5b4b117f3c54fe1p14d5a4jsn3ff5737e4aa5"
)

type attributes struct {
	Publish time.Time `json:"publishOn"`
	Title   string    `json:"title"`
}

type seekingAlphaNews struct {
	Attributes attributes `json:"attributes"`
}

type SeekingAlphaResponse struct {
	Data []seekingAlphaNews `json:data`
}

type Article struct {
	PublishOn time.Time
	Headline  string
}

func FetchNews(ticker string) ([]Article, error) {
	req, err := http.NewRequest(http.MethodGet, url+ticker, nil)

	if err != nil {
		return nil, err
	}

	req.Header.Add(apiKeyHeader, apiKey)

	client := http.Client{}
	resp, err := client.Do(req)

	if err != nil {
		return nil, err
	}

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("unsuccesful status code %d recieved", resp.StatusCode)
	}

	res := &SeekingAlphaResponse{}
	json.NewDecoder(resp.Body).Decode(res)

	var articles []Article

	for _, item := range res.Data {
		art := Article{
			PublishOn: item.Attributes.Publish,
			Headline:  item.Attributes.Title,
		}
		articles = append(articles, art)
	}

	return articles, nil
}

func Deliver(filePath string, selections []Selection) error {
	file, err := os.Create(filePath)
	if err != nil {
		return fmt.Errorf("error creating file: %w", err)
	}
	defer file.Close()

	encoder := json.NewEncoder(file)
	err = encoder.Encode(selections)
	if err != nil {
		return fmt.Errorf("error encoding selections: %w", err)
	}
	return nil
}

func main() {

	stocks, err := Load("./opg.csv")
	if err != nil {
		fmt.Print(err)

		return
	}

	stocks = slices.DeleteFunc(stocks, func(s Stock) bool {
		return math.Abs(s.Gap) < .1

	})

	var selections []Selection

	for _, stock := range stocks {
		position := Calculate(stock.Gap, stock.openingPrice)

		articles, err := FetchNews(stock.Ticker)
		if err != nil {
			log.Printf("error loading news about %s, %v", stock.Ticker, err)

			continue
		} else {
			log.Printf("found %d articles about %s", len(articles), stock.Ticker)
		}

		sel := Selection{
			Ticker:   stock.Ticker,
			Position: position,
			Article:  articles,
		}

		selections = append(selections, sel)
	}

	outputPath := "./opg.json"

	err = Deliver(outputPath, selections)
	if err != nil {
		log.Printf("Error writing output, %v", err)
		return
	}
}
