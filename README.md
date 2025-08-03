**-----THIS PROJECT ASSUMES THE TABLES ARE SMALL AND ALL INFO IS CONTAINED IN SINGLE PAGE------
The main database file consists of one or more pages. The size of a page is a power of two between 512 and 65536 inclusive. All pages within the same database are the same size. The page size for a database file is determined by the 2-byte integer located at an offset of 16 bytes from the beginning of the database file.

Pages are numbered beginning with 1. The maximum page number is 4294967294 (232 - 2). 

The CLI's input is parsed into a sequence consisting of:

SQL statements;
dot-commands; or
CLI comments

I will be creating dot commands like .dbinfo (type .help or .help TOPIC for knowing more)

for .dbinfo we need:-

database page size:  4096
write format:        1
read format:         1
...
number of tables:    5
schema size:         330
data version:        1

This is basic parsing.Every SQLite database contains a single "schema table" that stores the schema for that database.The sqlite_schema table contains one row for each table, index, view, and trigger.For Minimal Viable SQLite we do not require index,view ,trigger

Now we need to know the concept of b tree pages in SQLite .There are variants of Btree used in SQLite Tablebtree and indexbtree

A b-tree page is divided into regions in the following order:

The 100-byte database file header (found on page 1 only)
The 8 or 12 byte b-tree page header
The cell pointer array
Unallocated space
The cell content area
The reserved region

The page header appears directly after the file header.
Now header is of size 100 so it reads the first 100 section of page which is the File Header.
Next to File header is the Page Header for this Single page tables.
Hence the BHeader file is attached below ![PAGE HEADER FORMAT](image.png)
A b-tree page is divided into regions in the following order:

The 100-byte database file header (found on page 1 only)
The 8 or 12 byte b-tree page header
The cell pointer array
Unallocated space
The cell content area
The reserved region

The size of the reserved region is usually zero.
The cell pointer array consists of K 2-byte integer offsets to the cell contents. The cell pointers are arranged in key order with left-most cell (the cell with the smallest key) first and the right-most cell (the cell with the largest key) last.
the number of tables is in 103:105 part of the page
For extracting the Value is a string in the text encoding and (N-13)/2 bytes in length. The nul terminator is not stored.