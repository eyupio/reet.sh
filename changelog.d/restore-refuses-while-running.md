- **`reet backup restore` refuses while reet is running**: the command swapped the database files without checking that
  the server was stopped, so a server left running went on writing to the old copy and those writes were lost at the
  next start. It now stops with a sentence saying to stop reet first, before it changes anything.
