import { FileInput, FileInputDropzone, FileInputTrigger, formatFileSize } from '@ui-sdk/react/file-input';
import { FileArchive, Upload, X } from 'lucide-react';
import { buttonClass, IconButton } from './button';

/**
 * Files dropped on the zone or chosen with its button, listed by name and
 * size once chosen; with `multiple`, more join the list until `maxFiles`. Put
 * it in a `Field`, whose label names the button.
 */
export function FileDrop({
    files,
    accept,
    prompt,
    multiple = false,
    maxFiles,
    disabled = false,
    onChange,
}: {
    files: File[];
    accept: string[];
    prompt: string;
    multiple?: boolean;
    maxFiles?: number;
    disabled?: boolean;
    onChange: (files: File[]) => void;
}) {
    const full = !multiple ? files.length > 0 : maxFiles !== undefined && files.length >= maxFiles;
    return (
        <FileInput
            accept={accept}
            multiple={multiple}
            maxFiles={maxFiles}
            disabled={disabled}
            value={files}
            onValueChange={(value) => onChange(value)}
        >
            <div className="flex flex-col gap-2">
                {files.map((file, i) => (
                    <div
                        key={`${file.name}-${i}`}
                        className="flex min-w-0 items-center gap-3 rounded-control bg-soft py-2 pr-2 pl-3"
                    >
                        <FileArchive size={16} aria-hidden="true" className="flex-none text-mute" />
                        <span className="min-w-0 flex-1 truncate font-semibold">{file.name}</span>
                        <span className="flex-none text-meta text-mute">{formatFileSize(file.size)}</span>
                        <IconButton
                            label={`Remove ${file.name}`}
                            disabled={disabled}
                            onClick={() => onChange(files.filter((_, j) => j !== i))}
                        >
                            <X size={16} aria-hidden="true" />
                        </IconButton>
                    </div>
                ))}
                {!full && (
                    <FileInputDropzone className="flex flex-col items-center gap-3 rounded-control border-2 border-dashed border-line-strong px-4 py-6 text-center data-drag-accept:border-accent data-drag-accept:bg-accent-soft data-drag-reject:border-danger">
                        <Upload size={16} aria-hidden="true" className="text-mute" />
                        <p className="text-mute">{prompt}</p>
                        <FileInputTrigger className={buttonClass('secondary')}>
                            {multiple && files.length ? 'Add Files' : multiple ? 'Choose Files' : 'Choose File'}
                        </FileInputTrigger>
                    </FileInputDropzone>
                )}
            </div>
        </FileInput>
    );
}
