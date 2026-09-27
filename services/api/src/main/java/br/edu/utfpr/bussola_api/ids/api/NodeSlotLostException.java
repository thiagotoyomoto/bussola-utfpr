package br.edu.utfpr.bussola_api.ids.api;

public class NodeSlotLostException extends RuntimeException {

  private static final long serialVersionUID = 1L;

  public NodeSlotLostException(String message) {
    super(message);
  }

  public NodeSlotLostException(String message, Throwable cause) {
    super(message, cause);
  }
}
