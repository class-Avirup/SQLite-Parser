package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"log"
	"os"
	"strconv"
	"strings"

	"github.com/codecrafters-io/sqlite-starter-go/parser"
)

// DatabaseHeader represents the SQLite database header
type DatabaseHeader struct {
	DbPageSize uint16
}

// PageHeader represents a SQLite page header
type PageHeader struct {
	PageType  byte
	NoOfCells uint16
}

// SchemaTable represents a table in the SQLite schema
type SchemaTable struct {
	name       string
	rootPage   uint32
	sql        string
	table_name string
}

// Record represents a parsed database record
type Record struct {
	id     int
	values []interface{}
}

// Database represents the SQLite database
type Database struct {
	databaseFile io.ReadSeekCloser
	dbHeader     DatabaseHeader
	pageHeader   PageHeader
}

// NewDatabase creates a new Database instance
func NewDatabase(databaseFilePath string) (*Database, error) {
	databaseFile, err := os.Open(databaseFilePath)
	if err != nil {
		return nil, err
	}
	dbHeader := parseDatabaseHeader(databaseFile)

	return &Database{
		databaseFile: databaseFile,
		dbHeader:     dbHeader,
		pageHeader:   PageHeader{},
	}, nil
}

// parseDatabaseHeader parses the SQLite database header
func parseDatabaseHeader(file io.ReadSeeker) DatabaseHeader {
	header := make([]byte, 100)
	_, err := file.Read(header)
	if err != nil {
		log.Fatal(err)
	}

	return DatabaseHeader{
		DbPageSize: binary.BigEndian.Uint16(header[16:18]),
	}
}

// parsePageHeader parses a SQLite page header
func parsePageHeader(file io.ReadSeeker) PageHeader {
	header := make([]byte, 8)
	_, err := file.Read(header)
	if err != nil {
		log.Fatal(err)
	}

	return PageHeader{
		PageType:  header[0],
		NoOfCells: binary.BigEndian.Uint16(header[3:5]),
	}
}

// parseRootPageSchemaTable parses the schema tables from the root page
func parseRootPageSchemaTable(file io.ReadSeeker) []SchemaTable {
	// Read the schema page (page 1)
	page := make([]byte, 4096)
	_, err := file.Seek(0, io.SeekStart)
	if err != nil {
		log.Fatal(err)
	}
	_, err = file.Read(page)
	if err != nil {
		log.Fatal(err)
	}

	// Parse the number of cells
	numTables := binary.BigEndian.Uint16(page[103:105])

	// Parse cell pointers
	cellPointers := make([]uint16, numTables)
	for i := 0; i < int(numTables); i++ {
		offset := 108 + i*2
		cellPointers[i] = binary.BigEndian.Uint16(page[offset : offset+2])
	}

	// Parse each schema record
	tables := []SchemaTable{}
	for _, pointer := range cellPointers {
		record, err := readRecordAtOffsetFromPage(page, int64(pointer))
		if err != nil {
			log.Fatal(err)
		}

		serialTypes, bodyStart, err := parseRecord(record)
		if err != nil {
			log.Fatal(err)
		}

		body := record[bodyStart:]
		cursor := 0
		var schemaTable SchemaTable

		for i, st := range serialTypes {
			if st >= 13 && st%2 == 1 {
				length := (st - 13) / 2
				if cursor+length > len(body) {
					log.Fatal("body overrun for table name")
				}
				text := string(body[cursor : cursor+length])
				cursor += length

				switch i {
				case 1: // type (table/index)
				case 2: // name
					schemaTable.name = text
					schemaTable.table_name = text
				case 3: // root page
					if cursor+4 > len(body) {
						log.Fatal("invalid rootpage read")
					}
					schemaTable.rootPage = uint32(body[cursor])
					cursor++
				case 4: // sql
					schemaTable.sql = text
				}
			} else {
				cursor += getSerialTypeSize(nil, st)
			}
		}

		tables = append(tables, schemaTable)
	}

	return tables
}

// parseRecordFromStream parses a record from a stream
func parseRecordFromStream(stream io.Reader, valuesCount int) Record {
	parseVarint(stream) // size of record header

	serialTypes := make([]int, valuesCount)
	for i := 0; i < valuesCount; i++ {
		serialTypes[i] = parseVarint(stream)
	}
	values := make([]interface{}, valuesCount)
	for i, _type := range serialTypes {
		values[i] = parseRecordValues(stream, _type)
	}
	return Record{values: values}
}

// parseRecord parses a SQLite record from bytes
func parseRecord(record []byte) ([]int, int, error) {
	headerSize, n := readVarint(record)
	if int(headerSize) > len(record) {
		return nil, 0, fmt.Errorf("invalid header size")
	}

	serialTypes := []int{}
	cursor := n
	for cursor < int(headerSize) {
		st, stLen := readVarint(record[cursor:])
		serialTypes = append(serialTypes, int(st))
		cursor += stLen
	}

	bodyStart := int(headerSize)
	return serialTypes, bodyStart, nil
}

// parseRecordValues parses individual record values based on their serial type
func parseRecordValues(stream io.Reader, serialType int) interface{} {
	if serialType == 0 {
		return nil
	} else if serialType == 1 {
		return parseUInt8(stream)
	} else if serialType == 2 {
		return parseUInt16(stream)
	} else if serialType == 4 {
		return parseUInt32(stream)
	} else if serialType == 6 {
		return parseUInt64(stream)
	} else if serialType == 9 {
		return 1
	} else if serialType >= 13 && serialType%2 == 1 {
		textLen := (serialType - 13) / 2
		return parseString(stream, textLen)
	} else if serialType >= 12 && serialType%2 == 0 {
		blobLen := (serialType - 12) / 2
		return parseBytes(stream, blobLen)
	} else {
		log.Fatalf("Record format of serialType %d decoder not implemented", serialType)
		return -1
	}
}

// Helper functions
func parseVarint(stream io.Reader) int {
	var buf [1]byte
	var result int
	for i := 0; i < 9; i++ {
		_, err := io.ReadFull(stream, buf[:])
		if err != nil {
			log.Fatal(err)
		}
		result = (result << 7) | int(buf[0]&0x7F)
		if buf[0]&0x80 == 0 {
			break
		}
	}
	return result
}

func parseUInt8(stream io.Reader) uint8 {
	var buf [1]byte
	_, err := io.ReadFull(stream, buf[:])
	if err != nil {
		log.Fatal(err)
	}
	return buf[0]
}

func parseUInt16(stream io.Reader) uint16 {
	var buf [2]byte
	_, err := io.ReadFull(stream, buf[:])
	if err != nil {
		log.Fatal(err)
	}
	return binary.BigEndian.Uint16(buf[:])
}

func parseUInt32(stream io.Reader) uint32 {
	var buf [4]byte
	_, err := io.ReadFull(stream, buf[:])
	if err != nil {
		log.Fatal(err)
	}
	return binary.BigEndian.Uint32(buf[:])
}

func parseUInt64(stream io.Reader) uint64 {
	var buf [8]byte
	_, err := io.ReadFull(stream, buf[:])
	if err != nil {
		log.Fatal(err)
	}
	return binary.BigEndian.Uint64(buf[:])
}

func parseString(stream io.Reader, length int) string {
	buf := make([]byte, length)
	_, err := io.ReadFull(stream, buf)
	if err != nil {
		log.Fatal(err)
	}
	return string(buf)
}

func parseBytes(stream io.Reader, length int) []byte {
	buf := make([]byte, length)
	_, err := io.ReadFull(stream, buf)
	if err != nil {
		log.Fatal(err)
	}
	return buf
}

func readVarint(buf []byte) (uint64, int) {
	var result uint64
	for i := 0; i < 9 && i < len(buf); i++ {
		b := buf[i]

		if i == 8 {
			result = (result << 8) | uint64(b)
			return result, 9
		}

		result = (result << 7) | uint64(b&0x7F)

		if b&0x80 == 0 {
			return result, i + 1
		}
	}
	return result, 0
}

func readRecordAtOffsetFromPage(page []byte, offset int64) ([]byte, error) {
	if offset >= int64(len(page)) {
		return nil, fmt.Errorf("offset beyond buffer length")
	}

	buf := page[offset:]
	recordSize, n1 := readVarint(buf)
	_, n2 := readVarint(buf[n1:])

	start := n1 + n2
	end := start + int(recordSize)
	if end > len(buf) {
		return nil, fmt.Errorf("record exceeds buffer length")
	}

	return buf[start:end], nil
}

func getSerialTypeSize(stream io.Reader, st int) int {
	switch st {
	case 1:
		return 1
	case 2:
		return 2
	case 3:
		return 3
	case 4:
		return 4
	case 5:
		return 6
	case 6, 7:
		return 8
	case 8, 9:
		return 0
	default:
		return 0
	}
}

// Database methods
func (db *Database) parseSQLCommand(command string) {
	stmt, err := parser.NewParser(command).Parse()
	if err != nil {
		log.Fatal(err)
	}

	switch stmt := stmt.(type) {
	case *parser.SelectStmt:
		db.executeSelectStmt(stmt)
	default:
		fmt.Println("Not Implemented")
	}
}

func (db *Database) executeSelectStmt(stmt *parser.SelectStmt) {
	schemaTables := parseRootPageSchemaTable(db.databaseFile)
	for _, schemaTable := range schemaTables {
		for _, tableName := range stmt.TableNames {
			if tableName == schemaTable.name {
				db.getTableInfo(stmt, schemaTable)
			}
		}
	}
}

func (db *Database) getTableInfo(stmt *parser.SelectStmt, tableSchema SchemaTable) {
	// Execute functions if any
	db.executeFunctions(stmt.Functions, tableSchema)

	// Parse column names from CREATE SQL
	columns := parseColumnsFromCreateSQL(tableSchema)

	// Get records
	records := db.getRecords(int(tableSchema.rootPage), columns)

	// Filter records if any filters present
	records, err := db.filterRecords(records, stmt, columns)
	if err != nil {
		log.Fatalf("Error processing table %q, %s", tableSchema.table_name, err)
	}

	// Prepare results to print
	resultsToPrint := map[int][]string{}
	for i, record := range records {
		for _, columnName := range stmt.ColumnNames {
			columnOrder, exist := columns[columnName]
			if !exist {
				log.Fatalf("Cannot find column %q in table %q", columnName, tableSchema.table_name)
			}
			value := ""
			if columnOrder == -1 {
				value = strconv.Itoa(record.id)
			} else {
				value = record.values[columnOrder].(string)
			}
			resultsToPrint[i] = append(resultsToPrint[i], value)
		}
	}

	// Print results
	for i := range records {
		value, ok := resultsToPrint[i]
		if !ok {
			continue
		}
		for i, val := range value {
			if i == len(value)-1 {
				fmt.Printf("%s", val)
			} else {
				fmt.Printf("%s|", val)
			}
		}
		fmt.Println()
	}
}

func (db *Database) getRecords(tablePage int, columns map[string]int) []Record {
	tablePageOffset := (tablePage - 1) * int(db.dbHeader.DbPageSize)
	cellPointers := db.parseCellPointersFromPage(tablePageOffset)

	records := []Record{}
	recordLen := len(columns) - 1

	for _, pointer := range cellPointers {
		pointerOffset := tablePageOffset + int(pointer)
		db.databaseFile.Seek(int64(pointerOffset), io.SeekStart)

		switch db.pageHeader.PageType {
		case 13: // Leaf table
			id := scanCellHeader(db.pageHeader, db.databaseFile)
			record := parseRecordFromStream(db.databaseFile, recordLen)
			record.id = id
			records = append(records, record)
		case 5: // Interior table
			leftChildPointer := parseUInt32(db.databaseFile)
			parseVarint(db.databaseFile) // int key
			newRecords := db.getRecords(int(leftChildPointer), columns)
			records = append(records, newRecords...)
		default:
			log.Fatal("Unknown page Type, Implement for type", db.pageHeader.PageType)
		}
	}
	return records
}

func (db *Database) executeFunctions(functions []parser.SqlFunction, schemaTable SchemaTable) {
	if len(functions) == 0 {
		return
	}

	rootPage := int(schemaTable.rootPage)
	tablePageOffset := (rootPage - 1) * int(db.dbHeader.DbPageSize)
	db.databaseFile.Seek(int64(tablePageOffset), io.SeekStart)
	db.pageHeader = parsePageHeader(db.databaseFile)

	for _, function := range functions {
		if function.Name == "count" {
			fmt.Println(db.pageHeader.NoOfCells)
		} else {
			fmt.Printf("Not implemented Error, Select Function %q\n", function.Name)
		}
	}
}

func (db *Database) filterRecords(records []Record, stmt *parser.SelectStmt, columns map[string]int) ([]Record, error) {
	if len(stmt.Filters) == 0 {
		return records, nil
	}

	results := []Record{}
	for _, record := range records {
		match := true
		for columnName, filterValue := range stmt.Filters {
			columnOrder, exist := columns[columnName]
			if !exist {
				return nil, fmt.Errorf("Cannot find column %q", columnName)
			}

			var value string
			if columnOrder == -1 {
				value = strconv.Itoa(record.id)
			} else {
				valueRaw := record.values[columnOrder]
				if valueRaw == nil {
					match = false
					break
				}
				value = valueRaw.(string)
			}

			if filterValue.Value != strings.ToLower(value) {
				match = false
				break
			}
		}

		if match {
			results = append(results, record)
		}
	}
	return results, nil
}

func scanCellHeader(tablePageHeader PageHeader, databaseFile io.ReadSeeker) int {
	parseVarint(databaseFile)       // pay load
	id := parseVarint(databaseFile) // primary key int
	parseVarint(databaseFile)       // initial portion of payload
	return id
}

func (db *Database) parseCellPointersFromPage(dbPageOffset int) []uint16 {
	db.databaseFile.Seek(int64(dbPageOffset), io.SeekStart)
	db.pageHeader = parsePageHeader(db.databaseFile)

	cellPointers := make([]uint16, db.pageHeader.NoOfCells)
	for i := range cellPointers {
		cellPointers[i] = parseUInt16(db.databaseFile)
	}
	return cellPointers
}

func parseColumnsFromCreateSQL(tableSchema SchemaTable) map[string]int {
	sqlStmt, err := parser.NewParser(tableSchema.sql).Parse()
	if err != nil {
		log.Fatalf("Error parsing sql for table %q %q", tableSchema.table_name, tableSchema.sql)
	}

	createSqlStmt := sqlStmt.(*parser.CreateStmt)
	return arrangeColumnNameOrder(createSqlStmt)
}

func arrangeColumnNameOrder(stmt *parser.CreateStmt) map[string]int {
	result := map[string]int{}
	for i, dt := range stmt.Function.Arguments {
		order := i - 1
		result[dt.Name] = order
	}
	return result
}

// Main function
func main() {
	if len(os.Args) < 3 {
		fmt.Println("Usage: program <database file> <command>")
		os.Exit(1)
	}

	databaseFilePath := os.Args[1]
	command := os.Args[2]

	db, err := NewDatabase(databaseFilePath)
	if err != nil {
		log.Fatal(err)
	}
	defer db.databaseFile.Close()

	switch command {
	case ".dbinfo":
		fmt.Printf("database page size: %v\n", db.dbHeader.DbPageSize)
		fmt.Printf("number of tables: %v\n", len(parseRootPageSchemaTable(db.databaseFile)))
	case ".tables":
		tables := parseRootPageSchemaTable(db.databaseFile)
		for _, table := range tables {
			fmt.Print(table.name, " ")
		}
		fmt.Println()
	default:
		db.parseSQLCommand(command)
	}
}
