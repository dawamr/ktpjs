/**
 * Error hierarchy, spec §7. Every error derives from KtpOcrError and carries a
 * stable `code`, so consumers can branch on `instanceof` or on `code`.
 */
export class KtpOcrError extends Error {
  /** Stable machine-readable identifier for this error. */
  readonly code: string;

  constructor(message: string, code = 'KTP_OCR', options?: ErrorOptions) {
    super(message, options);
    this.name = 'KtpOcrError';
    this.code = code;
  }
}

/** SDK or WASM core failed to initialize. */
export class KtpInitError extends KtpOcrError {
  constructor(message: string, options?: ErrorOptions) {
    super(message, 'INIT', options);
    this.name = 'KtpInitError';
  }
}

/** A model asset could not be loaded (missing, corrupt, wrong format). */
export class KtpModelLoadError extends KtpOcrError {
  constructor(message: string, options?: ErrorOptions) {
    super(message, 'MODEL_LOAD', options);
    this.name = 'KtpModelLoadError';
  }
}

/** A loaded model failed its SHA-256 integrity check. */
export class KtpIntegrityError extends KtpOcrError {
  constructor(message: string, options?: ErrorOptions) {
    super(message, 'INTEGRITY', options);
    this.name = 'KtpIntegrityError';
  }
}

/** Input is not a supported image type or shape. */
export class KtpUnsupportedInputError extends KtpOcrError {
  constructor(message: string, options?: ErrorOptions) {
    super(message, 'UNSUPPORTED_INPUT', options);
    this.name = 'KtpUnsupportedInputError';
  }
}

/** The recognition pipeline failed at runtime. */
export class KtpRecognitionError extends KtpOcrError {
  constructor(message: string, options?: ErrorOptions) {
    super(message, 'RECOGNITION', options);
    this.name = 'KtpRecognitionError';
  }
}

/** `recognize()` was called after `dispose()`. */
export class KtpDisposedError extends KtpOcrError {
  constructor(message: string, options?: ErrorOptions) {
    super(message, 'DISPOSED', options);
    this.name = 'KtpDisposedError';
  }
}
