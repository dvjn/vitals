import { FileInput, FileInputDropzone, FileInputTrigger, formatFileSize } from '@ui-sdk/react/file-input';
import { FileArchive, Upload, X } from 'lucide-react';
import { buttonClass, IconButton } from './button';

/**
 * One file, dropped on the zone or chosen with its button, shown by name and
 * size once chosen. Put it in a `Field`, whose label names the button.
 */
export function FileDrop({
    file,
    accept,
    prompt,
    disabled = false,
    onChange,
}: {
    file: File | null;
    accept: string[];
    prompt: string;
    disabled?: boolean;
    onChange: (file: File | null) => void;
}) {
    return (
        <FileInput
            accept={accept}
            disabled={disabled}
            value={file ? [file] : []}
            onValueChange={(files) => onChange(files[0] ?? null)}
        >
            {file ? (
                <div className="flex min-w-0 items-center gap-3 rounded-control bg-soft py-2 pr-2 pl-3">
                    <FileArchive size={16} aria-hidden="true" className="flex-none text-mute" />
                    <span className="min-w-0 flex-1 truncate font-semibold">{file.name}</span>
                    <span className="flex-none text-meta text-mute">{formatFileSize(file.size)}</span>
                    <IconButton label={`Remove ${file.name}`} disabled={disabled} onClick={() => onChange(null)}>
                        <X size={16} aria-hidden="true" />
                    </IconButton>
                </div>
            ) : (
                <FileInputDropzone className="flex flex-col items-center gap-3 rounded-control border-2 border-dashed border-line-strong px-4 py-6 text-center data-drag-accept:border-accent data-drag-accept:bg-accent-soft data-drag-reject:border-danger">
                    <Upload size={16} aria-hidden="true" className="text-mute" />
                    <p className="text-mute">{prompt}</p>
                    <FileInputTrigger className={buttonClass('secondary')}>Choose File</FileInputTrigger>
                </FileInputDropzone>
            )}
        </FileInput>
    );
}
