module Format
  def self.table(rows)
    rows.map { |row| "| #{row} |" }.join("\n")
  end
end
