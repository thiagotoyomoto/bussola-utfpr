package br.edu.utfpr.bussola_api.ids.infrastructure;

public class NoNodeSlotAvailableException extends RuntimeException {

  private static final long serialVersionUID = 1L;

  public NoNodeSlotAvailableException(String message) {
    super(message);
  }

  public NoNodeSlotAvailableException(String message, Throwable cause) {
    super(message, cause);
  }
}
