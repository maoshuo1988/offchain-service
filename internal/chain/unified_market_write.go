package chain

import (
	"context"
	"crypto/ecdsa"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"math/big"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	// debug_traceCall uses the underlying RPC client.
)

func decodeRevertData(parsed abi.ABI, data []byte) string {
	if len(data) == 0 {
		return "<empty revert data>"
	}
	// Solidity revert patterns:
	// - Error(string): 0x08c379a0 + abi.encode(string)
	// - Panic(uint256): 0x4e487b71 + abi.encode(uint256)
	if len(data) >= 4 {
		sel := hex.EncodeToString(data[:4])
		if sel == "08c379a0" {
			// Error(string)
			argsType := mustABIType("string")
			args, err := abi.Arguments{{Type: argsType}}.Unpack(data[4:])
			if err == nil && len(args) == 1 {
				if s, ok := args[0].(string); ok {
					return fmt.Sprintf("Error(string): %s", s)
				}
			}
			return "Error(string): <failed to decode>"
		}
		if sel == "4e487b71" {
			argsType := mustABIType("uint256")
			args, err := abi.Arguments{{Type: argsType}}.Unpack(data[4:])
			if err == nil && len(args) == 1 {
				if n, ok := args[0].(*big.Int); ok {
					return fmt.Sprintf("Panic(uint256): %s", n.String())
				}
			}
			return "Panic(uint256): <failed to decode>"
		}
		// try custom errors from ABI (best-effort; selector mapping can vary across go-ethereum versions)
		_ = parsed
		return fmt.Sprintf("CustomError/Unknown (selector=0x%s, data=0x%s)", sel, hex.EncodeToString(data))
	}
	return fmt.Sprintf("Unknown revert data: 0x%s", hex.EncodeToString(data))
}

func mustABIType(t string) abi.Type {
	at, err := abi.NewType(t, "", nil)
	if err != nil {
		panic(err)
	}
	return at
}

type CreateMarketResult struct {
	TxHash      common.Hash
	BlockNumber uint64

	MarketID    common.Hash
	QuestionID  common.Hash
	ConditionID common.Hash
	Maker       common.Address

	// optional fields (kept for DB schema compatibility)
	Oracle          common.Address
	CollateralToken common.Address
}

type ErrInsufficientAllowance struct {
	Collateral common.Address
	Owner      common.Address
	Spender    common.Address
	Need       *big.Int
	Have       *big.Int
}

func (e *ErrInsufficientAllowance) Error() string {
	need := "<nil>"
	have := "<nil>"
	if e.Need != nil {
		need = e.Need.String()
	}
	if e.Have != nil {
		have = e.Have.String()
	}
	return fmt.Sprintf("insufficient allowance: collateral=%s owner=%s spender=%s have=%s need=%s", e.Collateral.Hex(), e.Owner.Hex(), e.Spender.Hex(), have, need)
}

func parsePrivKey(hexKey string) (*ecdsa.PrivateKey, error) {
	hexKey = strings.TrimSpace(hexKey)
	hexKey = strings.TrimPrefix(hexKey, "0x")
	if hexKey == "" {
		return nil, errors.New("empty private key")
	}
	return crypto.HexToECDSA(hexKey)
}

// CreateMarketAndWait broadcasts UnifiedMarket.createMarket(questionText, initialLiquidity) and waits for receipt.
// initialLiquidity is base-10 uint256 string.
func (c *Client) CreateMarketAndWait(ctx context.Context, privKeyHex string, unifiedMarket common.Address, questionText string, initialLiquidity string) (*CreateMarketResult, error) {
	if c == nil || c.ec == nil {
		return nil, errors.New("nil chain client")
	}
	pk, err := parsePrivKey(privKeyHex)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(questionText) == "" {
		return nil, errors.New("empty questionText")
	}
	liq, ok := new(big.Int).SetString(strings.TrimSpace(initialLiquidity), 10)
	if !ok {
		return nil, errors.New("invalid initialLiquidity")
	}

	chainID, err := c.ec.ChainID(ctx)
	if err != nil {
		return nil, err
	}
	auth, err := bind.NewKeyedTransactorWithChainID(pk, chainID)
	if err != nil {
		return nil, err
	}
	auth.Context = ctx

	parsed, err := abi.JSON(strings.NewReader(UnifiedMarketABI))
	if err != nil {
		return nil, err
	}

	// Fast precheck: ensure operator has enough allowance for collateralToken.transferFrom.
	// This avoids opaque "execution reverted" on public RPCs.
	{
		ctxChk, cancelChk := context.WithTimeout(ctx, 10*time.Second)
		defer cancelChk()
		collData, err2 := parsed.Pack("collateralToken")
		if err2 == nil {
			out, err3 := c.ec.CallContract(ctxChk, ethereum.CallMsg{To: &unifiedMarket, Data: collData}, nil)
			if err3 == nil {
				vals, err4 := parsed.Unpack("collateralToken", out)
				if err4 == nil && len(vals) == 1 {
					if collateral, ok2 := vals[0].(common.Address); ok2 {
						have, err5 := c.Allowance(ctxChk, collateral, auth.From, unifiedMarket)
						if err5 == nil && have != nil && have.Cmp(liq) < 0 {
							return nil, &ErrInsufficientAllowance{
								Collateral: collateral,
								Owner:      auth.From,
								Spender:    unifiedMarket,
								Need:       new(big.Int).Set(liq),
								Have:       new(big.Int).Set(have),
							}
						}
					}
				}
			}
		}
	}

	// Preflight: simulate to capture revert data early (helps diagnose "execution reverted").
	callData, err := parsed.Pack("createMarket", questionText, liq)
	if err != nil {
		return nil, err
	}
	from := auth.From
	ctxSim, cancelSim := context.WithTimeout(ctx, 20*time.Second)
	_, simErr := c.ec.CallContract(ctxSim, ethereum.CallMsg{From: from, To: &unifiedMarket, Data: callData}, nil)
	cancelSim()
	if simErr != nil {
		// Extra diagnostics: if RPC doesn't return revert data, we still try to infer common causes.
		// UnifiedMarket.createMarket typically reverts due to:
		// - EmptyQuestion / ZeroLiquidity
		// - MarketExists
		// - collateralToken.transferFrom failure (insufficient balance/allowance)
		// We'll log operator's collateral balance/allowance best-effort.
		{
			ctxDiag, cancelDiag := context.WithTimeout(ctx, 10*time.Second)
			defer cancelDiag()
			collData, err2 := parsed.Pack("collateralToken")
			if err2 == nil {
				out, err3 := c.ec.CallContract(ctxDiag, ethereum.CallMsg{To: &unifiedMarket, Data: collData}, nil)
				if err3 == nil {
					vals, err4 := parsed.Unpack("collateralToken", out)
					if err4 == nil && len(vals) == 1 {
						if collateral, ok2 := vals[0].(common.Address); ok2 {
							bal, balErr := c.BalanceOf(ctxDiag, collateral, from)
							all, allErr := c.Allowance(ctxDiag, collateral, from, unifiedMarket)
							log.Printf("[chain] createMarket diagnostics: collateral=%s operator=%s balance=%v balanceErr=%v allowance=%v allowanceErr=%v", collateral.Hex(), from.Hex(), bal, balErr, all, allErr)
						}
					}
				}
			}
		}

		// Try to decode revert reason (best-effort).
		// We avoid relying on go-ethereum's DataError interface (it moved across versions),
		// and instead extract a 0x-prefixed hex blob from the error string when present.
		errStr := simErr.Error()
		if idx := strings.Index(errStr, "0x"); idx >= 0 {
			// take the longest hex tail
			raw := errStr[idx:]
			// trim non-hex suffix
			end := len(raw)
			for i := 2; i < len(raw); i++ {
				ch := raw[i]
				isHex := (ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')
				if !isHex {
					end = i
					break
				}
			}
			raw = raw[:end]
			b := common.FromHex(raw)
			if len(b) > 0 {
				log.Printf("[chain] createMarket preflight revertData=%s", decodeRevertData(parsed, b))
			}
		} else {
			log.Printf("[chain] createMarket preflight revertData=<not found in rpc error>")
		}
		log.Printf("[chain] createMarket preflight failed: from=%s unifiedMarket=%s liq=%s err=%v", from.Hex(), unifiedMarket.Hex(), liq.String(), simErr)

		// Best-effort: try debug_traceCall for a proper revert reason/stack (only if RPC supports it).
		if c.ec != nil {
			rpcClient := c.ec.Client()
			if rpcClient != nil {
				var traceResult map[string]any
				traceCtx, cancelTrace := context.WithTimeout(ctx, 25*time.Second)
				defer cancelTrace()
				// Some providers require tracer config; we'll ask for a vanilla callTracer.
				call := map[string]any{
					"from": from.Hex(),
					"to": unifiedMarket.Hex(),
					"data": "0x" + hex.EncodeToString(callData),
				}
				opts := map[string]any{"tracer": "callTracer"}
				err2 := rpcClient.CallContext(traceCtx, &traceResult, "debug_traceCall", call, "latest", opts)
				if err2 != nil {
					// Many providers (or plans) don't support debug APIs; just log and continue.
					log.Printf("[chain] debug_traceCall failed (ignored): err=%v", err2)
				} else {
					log.Printf("[chain] debug_traceCall result (callTracer): %v", traceResult)
				}
			}
		}

		// Try ExtractRevertReason if available by attempting EstimateGas (some RPCs return data there).
		ctxEst, cancelEst := context.WithTimeout(ctx, 20*time.Second)
		_, estErr := c.ec.EstimateGas(ctxEst, ethereum.CallMsg{From: from, To: &unifiedMarket, Data: callData})
		cancelEst()
		if estErr != nil {
			log.Printf("[chain] createMarket estimateGas failed too: err=%v", estErr)
		}
		return nil, fmt.Errorf("createMarket preflight revert: %w", simErr)
	}

	contract := bind.NewBoundContract(unifiedMarket, parsed, c.ec, c.ec, c.ec)
	ctxSend, cancelSend := context.WithTimeout(ctx, 60*time.Second)
	defer cancelSend()
	auth2 := *auth
	auth2.Context = ctxSend

	txn, err := contract.Transact(&auth2, "createMarket", questionText, liq)
	if err != nil {
		log.Printf("[chain] createMarket send failed: from=%s unifiedMarket=%s liq=%s err=%v", auth.From.Hex(), unifiedMarket.Hex(), liq.String(), err)
		return nil, err
	}
	log.Printf("[chain] createMarket sent: tx=%s from=%s unifiedMarket=%s liq=%s", txn.Hash().Hex(), auth.From.Hex(), unifiedMarket.Hex(), liq.String())

	ctxWait, cancelWait := context.WithTimeout(ctx, 2*time.Minute)
	defer cancelWait()
	rec, err := bind.WaitMined(ctxWait, c.ec, txn)
	if err != nil {
		log.Printf("[chain] createMarket wait mined failed: tx=%s err=%v", txn.Hash().Hex(), err)
		return nil, err
	}
	if rec == nil {
		return nil, errors.New("nil receipt")
	}
	if rec.Status != types.ReceiptStatusSuccessful {
		// Try to get revert data by re-simulating at the same block.
		ctxRe, cancelRe := context.WithTimeout(ctx, 20*time.Second)
		data, callErr := c.ec.CallContract(ctxRe, ethereum.CallMsg{From: auth.From, To: &unifiedMarket, Data: callData}, rec.BlockNumber)
		cancelRe()
		if callErr != nil {
			log.Printf("[chain] createMarket reverted: tx=%s block=%s callErr=%v", txn.Hash().Hex(), rec.BlockNumber.String(), callErr)
		} else {
			log.Printf("[chain] createMarket reverted: tx=%s block=%s revertData=%s", txn.Hash().Hex(), rec.BlockNumber.String(), decodeRevertData(parsed, data))
		}
		return nil, fmt.Errorf("tx reverted: %s", txn.Hash().Hex())
	}

	evt := parsed.Events["MarketCreated"]
	var out CreateMarketResult
	out.TxHash = txn.Hash()
	out.BlockNumber = rec.BlockNumber.Uint64()

	for _, lg := range rec.Logs {
		if lg == nil {
			continue
		}
		if len(lg.Topics) == 0 || lg.Topics[0] != evt.ID {
			continue
		}
		if len(lg.Topics) < 4 {
			continue
		}
		var decoded struct{ Maker common.Address }
		if err := parsed.UnpackIntoInterface(&decoded, "MarketCreated", lg.Data); err != nil {
			continue
		}
		out.MarketID = common.BytesToHash(lg.Topics[1].Bytes())
		out.QuestionID = common.BytesToHash(lg.Topics[2].Bytes())
		out.ConditionID = common.BytesToHash(lg.Topics[3].Bytes())
		out.Maker = decoded.Maker
		break
	}
	if (out.MarketID == common.Hash{}) {
		return nil, errors.New("MarketCreated not found in receipt logs")
	}
	return &out, nil
}
