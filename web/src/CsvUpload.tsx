import { FileUpload } from "@metap/ui";
import { useText } from "./useText";

/** Takes one file of a spreadsheet and gives its text. */
export function CsvUpload({
  hint,
  disabled,
  onFile,
}: {
  hint: string;
  disabled?: boolean;
  onFile: (content: string) => void;
}) {
  const text = useText();
  return (
    <FileUpload
      accept=".csv,.txt,.tsv"
      prompt={text("chooseFile")}
      dropPrompt={text("dropFile")}
      rejectionText={() => text("notACsv")}
      helperText={hint}
      disabled={disabled}
      value={[]}
      onFilesChange={([file]) => {
        if (file) void file.text().then(onFile);
      }}
    />
  );
}
