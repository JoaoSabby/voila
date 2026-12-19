package source

import (
	"errors"
	"fmt"
	"io"
	"math/big"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/parquet-go/parquet-go"
	"github.com/parquet-go/parquet-go/format"
)

// Object e o retorno de um no gravado em parquet: colunas, total de linhas e as
// primeiras linhas formatadas como texto.
type Object struct {
	Columns []string   `json:"columns"`
	Rows    [][]string `json:"rows"`
	NumRows int64      `json:"numRows"`
}

// ReadObject le as primeiras limit linhas de um arquivo parquet.
func ReadObject(path string, limit int) (obj Object, err error) {
	// O parquet-go entra em panico com arquivo corrompido (contagem negativa, fatia fora do
	// limite): vira erro, como qualquer outra falha de leitura
	defer func() {
		if r := recover(); r != nil {
			obj, err = Object{}, fmt.Errorf("lendo retorno %s: arquivo corrompido: %v", path, r)
		}
	}()
	file, err := os.Open(path)
	if err != nil {
		return Object{}, fmt.Errorf("lendo retorno %s: %w", path, err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return Object{}, fmt.Errorf("lendo retorno %s: %w", path, err)
	}
	pf, err := parquet.OpenFile(file, info.Size())
	if err != nil {
		return Object{}, fmt.Errorf("lendo retorno %s: %w", path, err)
	}
	schema := pf.Schema()
	leaves := schema.Columns()
	// Listas vazias em vez de nil: no JSON saem como [], que a tela percorre sem erro
	obj = Object{Columns: []string{}, Rows: [][]string{}, NumRows: pf.NumRows()}
	types := make([]*format.LogicalType, len(leaves))
	for k, p := range leaves {
		obj.Columns = append(obj.Columns, strings.Join(p, "."))
		if leaf, ok := schema.Lookup(p...); ok {
			types[k] = leaf.Node.Type().LogicalType()
		}
	}
	reader := parquet.NewReader(pf)
	defer reader.Close()
	rows := make([]parquet.Row, limit)
	n, err := reader.ReadRows(rows)
	if err != nil && !errors.Is(err, io.EOF) {
		return Object{}, fmt.Errorf("lendo retorno %s: %w", path, err)
	}
	for _, row := range rows[:n] {
		cells := make([]string, len(leaves))
		for _, v := range row {
			if c := v.Column(); c >= 0 && c < len(cells) {
				cells[c] = joinCell(cells[c], formatValue(v, types[c]))
			}
		}
		obj.Rows = append(obj.Rows, cells)
	}
	return obj, nil
}

// joinCell junta os valores de uma coluna repetida (lista) numa celula.
func joinCell(cell, value string) string {
	if cell == "" {
		return value
	}
	return cell + ", " + value
}

// formatValue converte o valor fisico conforme o tipo logico (data, instante, decimal, texto).
func formatValue(v parquet.Value, lt *format.LogicalType) string {
	if v.IsNull() {
		return "NA"
	}
	if lt != nil {
		switch t := lt.Value.(type) {
		case *format.DateType:
			return time.Unix(int64(v.Int32())*86400, 0).UTC().Format("2006-01-02")
		case *format.TimestampType:
			unit := time.Millisecond
			if t.Unit.Value != nil {
				unit = t.Unit.Value.Duration()
			}
			// Instante em UTC (POSIXct do R) vai para a hora local, como no log; sem UTC, a
			// hora gravada ja e a de parede
			ts := time.Unix(0, v.Int64()*int64(unit)).UTC()
			if t.IsAdjustedToUTC {
				ts = ts.Local()
			}
			return ts.Format("2006-01-02 15:04:05.000")
		case *format.DecimalType:
			return formatDecimal(v, int(t.Scale))
		}
	}
	switch v.Kind() {
	case parquet.ByteArray, parquet.FixedLenByteArray:
		return string(v.ByteArray())
	case parquet.Float:
		return strconv.FormatFloat(float64(v.Float()), 'g', -1, 32)
	case parquet.Double:
		return strconv.FormatFloat(v.Double(), 'g', -1, 64)
	}
	return v.String()
}

// formatDecimal escala o inteiro guardado (int32, int64 ou bytes big-endian com sinal).
func formatDecimal(v parquet.Value, scale int) string {
	unscaled := new(big.Int)
	switch v.Kind() {
	case parquet.Int32:
		unscaled.SetInt64(int64(v.Int32()))
	case parquet.Int64:
		unscaled.SetInt64(v.Int64())
	default:
		b := v.ByteArray()
		unscaled.SetBytes(b)
		if len(b) > 0 && b[0]&0x80 != 0 {
			unscaled.Sub(unscaled, new(big.Int).Lsh(big.NewInt(1), uint(len(b)*8)))
		}
	}
	return new(big.Rat).SetFrac(unscaled, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(scale)), nil)).FloatString(scale)
}
