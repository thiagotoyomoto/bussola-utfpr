package br.edu.utfpr.bussola_api.ids.api;

public class NodeSlotNotClaimedException extends RuntimeException {

  private static final long serialVersionUID = 1L;

  public NodeSlotNotClaimedException(String message) {
    super(message);
  }

  public NodeSlotNotClaimedException(String message, Throwable cause) {
    super(message, cause);
  }
}
